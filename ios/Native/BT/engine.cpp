// 为插件提供隔离的本地 BitTorrent 会话，不包含搜索网站或平台业务。
#include "mb_torrent.h"
#include "json.hpp"
#include <libtorrent/session.hpp>
#include <libtorrent/settings_pack.hpp>
#include <libtorrent/magnet_uri.hpp>
#include <libtorrent/torrent_info.hpp>
#include <libtorrent/torrent_status.hpp>
#include <libtorrent/create_torrent.hpp>
#include <libtorrent/bencode.hpp>
#include <libtorrent/read_resume_data.hpp>
#include <libtorrent/write_resume_data.hpp>
#include <libtorrent/alert_types.hpp>
#include <filesystem>
#include <fstream>
#include <map>
#include <cstring>
#include <cstdlib>
#include <iostream>

namespace fs = std::filesystem;
namespace lt = libtorrent;
using json = nlohmann::json;

static std::string hash_string(lt::info_hash_t const &hashes) {
    auto bytes = hashes.has_v2() ? hashes.v2.to_string() : hashes.v1.to_string();
    static char const digits[] = "0123456789abcdef";
    std::string result;
    for (unsigned char c : bytes) { result += digits[c >> 4]; result += digits[c & 15]; }
    return result;
}

static void atomic_write(fs::path const &path, std::string const &data) {
    auto temporary = path; temporary += ".tmp";
    { std::ofstream out(temporary, std::ios::binary); out.write(data.data(), data.size());
      if (!out.good()) throw std::runtime_error("无法保存 BT 下载状态"); }
    fs::rename(temporary, path);
}

struct Task {
    std::string magnet;
    lt::torrent_handle handle;
    bool downloading = false;
    bool paused = false;
};

class Engine {
    fs::path root;
    fs::path downloads;
    lt::session session;
    std::map<std::string, Task> tasks;
    static lt::settings_pack settings() {
        lt::settings_pack s;
        s.set_str(lt::settings_pack::listen_interfaces, "0.0.0.0:0,[::]:0");
        s.set_str(lt::settings_pack::user_agent, "Shanhai-BT/1.0");
        s.set_int(lt::settings_pack::alert_mask, lt::alert_category::storage | lt::alert_category::status | lt::alert_category::error);
        if (std::getenv("MB_BT_TEST_OFFLINE")) {
            s.set_int(lt::settings_pack::alert_mask, lt::alert_category::all);
            s.set_bool(lt::settings_pack::enable_dht, false);
            s.set_bool(lt::settings_pack::enable_lsd, false);
            s.set_bool(lt::settings_pack::enable_upnp, false);
            s.set_bool(lt::settings_pack::enable_natpmp, false);
        }
        return s;
    }
    void save() {
        json data = json::array();
        for (auto const &[id, task] : tasks)
            data.push_back({{"magnet", task.magnet}, {"downloading", task.downloading}, {"paused", task.paused}});
        atomic_write(root / "tasks.json", data.dump());
    }
    void alerts() {
        std::vector<lt::alert *> events; session.pop_alerts(&events);
        for (auto event : events) {
            if (std::getenv("MB_BT_TEST_DEBUG")) std::cerr << event->message() << std::endl;
            if (auto a = lt::alert_cast<lt::save_resume_data_alert>(event)) {
                auto id = hash_string(a->handle.info_hashes());
                auto bytes = lt::write_resume_data_buf(a->params);
                atomic_write(root / (id + ".resume"), std::string(bytes.data(), bytes.size()));
            }
        }
    }
    std::string add(std::string const &magnet, bool downloading, bool paused) {
        if (magnet.size() > 65536 || magnet.rfind("magnet:?", 0) != 0)
            throw std::runtime_error("请输入完整的磁力链接");
        lt::error_code ec;
        auto p = lt::parse_magnet_uri(magnet, ec);
        if (ec || !(p.info_hashes.has_v1() || p.info_hashes.has_v2()))
            throw std::runtime_error("磁力链接缺少有效的资源哈希");
        auto id = hash_string(p.info_hashes);
        if (tasks.count(id)) return id;
        auto resume = root / (id + ".resume");
        if (fs::is_regular_file(resume)) {
            std::ifstream in(resume, std::ios::binary);
            std::string bytes((std::istreambuf_iterator<char>(in)), {});
            auto restored = lt::read_resume_data(lt::span<char const>(bytes.data(), bytes.size()), ec);
            if (!ec && hash_string(restored.info_hashes) == id) p = std::move(restored);
        }
        auto destination = downloads / id;
        fs::create_directories(destination);
        p.save_path = destination.string();
        p.flags &= ~lt::torrent_flags::auto_managed;
        p.flags &= ~lt::torrent_flags::paused;
        if (paused) p.flags |= lt::torrent_flags::paused;
        if (!downloading) p.flags |= lt::torrent_flags::default_dont_download;
        else p.flags &= ~lt::torrent_flags::default_dont_download;
        if (p.ti) p.file_priorities.assign(p.ti->num_files(), downloading ? lt::default_priority : lt::dont_download);
        auto handle = session.add_torrent(std::move(p), ec);
        if (ec) throw std::runtime_error("无法添加下载：" + ec.message());
        tasks.emplace(id, Task{magnet, handle, downloading, paused});
        return id;
    }
    json snapshot(std::string const &id) {
        auto &task = tasks.at(id);
        auto status = task.handle.status();
        json result = {{"id", id}, {"magnet", task.magnet}, {"name", status.name},
            {"downloaded", status.total_done}, {"downloadRate", status.download_payload_rate},
            {"uploadRate", status.upload_payload_rate}, {"peers", status.num_peers},
            {"savePath", status.save_path}, {"files", json::array()}};
        std::string state = !status.has_metadata ? "metadata" : task.downloading ? "downloading" : "ready";
        auto info = task.handle.torrent_file();
        if (info) {
            auto const &files = info->files();
            auto progress = task.handle.file_progress(lt::torrent_handle::piece_granularity);
            std::int64_t complete = 0, total_size = 0;
            for (auto index : files.file_range()) {
                if (files.pad_file_at(index)) continue;
                auto name = files.file_path(index);
                fs::path relative(name);
                if (relative.is_absolute()) throw std::runtime_error("种子包含不安全的文件路径");
                for (auto const &part : relative) if (part == "..") throw std::runtime_error("种子包含不安全的文件路径");
                auto done = progress.at(static_cast<int>(index));
                complete += done; total_size += files.file_size(index);
                auto path = downloads / id / relative;
                json file = {{"index", static_cast<int>(index)}, {"name", name}, {"size", files.file_size(index)}, {"downloaded", done}};
                if (done == files.file_size(index) && fs::is_regular_file(path)) file["path"] = path.string();
                result["files"].push_back(file);
            }
            result["size"] = total_size;
            result["progress"] = total_size > 0 ? double(complete) / total_size : 1.0;
            if (complete >= total_size) state = "complete";
            task.handle.save_resume_data();
        }
        if (task.paused && state != "complete") state = "paused";
        if (status.errc) { state = "error"; result["error"] = status.errc.message(); }
        result["state"] = state;
        return result;
    }
public:
    explicit Engine(char const *directory, char const *download_directory = nullptr) : root(fs::absolute(directory)), downloads(download_directory ? fs::absolute(download_directory) : root / "downloads"), session(settings()) {
        fs::create_directories(root);
        auto state = root / "tasks.json";
        if (fs::exists(state)) {
            std::ifstream input(state); auto data = json::parse(input);
            for (auto const &item : data) add(item.at("magnet"), item.value("downloading", false), item.value("paused", false));
        }
    }
    json request(json const &input) {
        alerts();
        auto action = input.at("action").get<std::string>();
        if (action == "list") {
            json result = json::array();
            for (auto const &[id, task] : tasks) result.push_back(snapshot(id));
            return result;
        }
        std::string id = input.value("id", "");
        if (action == "inspect" || action == "start") {
            if (input.contains("magnet")) id = add(input.at("magnet"), action == "start", false);
        }
        if (!tasks.count(id)) throw std::runtime_error("下载任务不存在");
        auto &task = tasks.at(id);
        if (action == "start" || action == "resume") {
            if (!task.downloading) {
                // 元数据任务会被 peer 标记为不需要内容；重建传输句柄，清掉旧的 finished/peer 退避状态。
                lt::error_code restart_error;
                auto parameters = lt::parse_magnet_uri(task.magnet, restart_error);
                if (restart_error) throw std::runtime_error(restart_error.message());
                if (auto metadata = task.handle.torrent_file()) parameters.ti = std::make_shared<lt::torrent_info>(*metadata);
                parameters.save_path = (downloads / id).string();
                parameters.flags &= ~(lt::torrent_flags::auto_managed | lt::torrent_flags::paused | lt::torrent_flags::default_dont_download);
                if (parameters.ti) parameters.file_priorities.assign(parameters.ti->num_files(), lt::default_priority);
                session.remove_torrent(task.handle);
                task.handle = session.add_torrent(std::move(parameters), restart_error);
                if (restart_error) throw std::runtime_error(restart_error.message());
            }
            task.downloading = true; task.paused = false;
            task.handle.unset_flags(lt::torrent_flags::default_dont_download);
            if (auto info = task.handle.torrent_file()) task.handle.prioritize_files(std::vector<lt::download_priority_t>(info->num_files(), lt::default_priority));
            task.handle.resume();
            lt::error_code peer_error;
            auto parameters = lt::parse_magnet_uri(task.magnet, peer_error);
            if (!peer_error) for (auto const &peer : parameters.peers) task.handle.connect_peer(peer);
            task.handle.force_reannounce();
            save();
        } else if (action == "pause") { task.paused = true; task.handle.pause(); save(); }
        else if (action == "remove") {
            session.remove_torrent(task.handle);
            tasks.erase(id); save();
            return {{"removed", true}};
        } else if (action != "status" && action != "inspect") throw std::runtime_error("不支持的下载操作");
        if (action == "inspect") save();
        return snapshot(id);
    }
};

extern "C" void *mb_torrent_open(char const *directory) {
    try { return new Engine(directory); } catch (...) { return nullptr; }
}
extern "C" void *mb_torrent_open_with_downloads(char const *directory, char const *downloads) {
    try { return new Engine(directory, downloads); } catch (...) { return nullptr; }
}
extern "C" char *mb_torrent_request(void *engine, char const *request) {
    try { return strdup(json({{"value", static_cast<Engine *>(engine)->request(json::parse(request))}}).dump().c_str()); }
    catch (std::exception const &e) { return strdup(json({{"error", e.what()}}).dump().c_str()); }
}
extern "C" void mb_torrent_free(char *value) { std::free(value); }
extern "C" void mb_torrent_close(void *engine) { delete static_cast<Engine *>(engine); }
