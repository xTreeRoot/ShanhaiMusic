// 为插件提供隔离的本地 BitTorrent 会话，不包含搜索网站或平台业务。
#include "mb_torrent.h"
#include "json.hpp"
#include <libtorrent/session.hpp>
#include <libtorrent/session_params.hpp>
#include <libtorrent/load_torrent.hpp>
#include <chrono>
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
    bool metadata_saved = false;
    std::int64_t local_bytes = 0;
    std::int64_t saved_done = -1;
    std::chrono::steady_clock::time_point saved_at{}, announced_at{};
    std::chrono::steady_clock::time_point added_at = std::chrono::steady_clock::now();
    std::map<lt::piece_index_t, std::chrono::steady_clock::time_point> stream_deadlines;
};

class Engine {
    fs::path root;
    fs::path downloads;
    lt::session session;
    std::map<std::string, Task> tasks;
    std::chrono::steady_clock::time_point session_saved_at{};
    static bool matches(lt::info_hash_t const &expected, lt::info_hash_t const &actual) {
        if (expected.has_v1() && (!actual.has_v1() || expected.v1 != actual.v1)) return false;
        if (expected.has_v2() && (!actual.has_v2() || expected.v2 != actual.v2)) return false;
        return expected.has_v1() || expected.has_v2();
    }
    static std::string read_file(fs::path const &path) {
        if (!fs::is_regular_file(path) || fs::file_size(path) > 8 * 1024 * 1024) return {};
        std::ifstream file(path, std::ios::binary);
        return std::string((std::istreambuf_iterator<char>(file)), {});
    }
    static std::int64_t local_bytes(fs::path const &path) {
        std::int64_t total = 0;
        if (!fs::is_directory(path)) return total;
        int count = 0;
        for (auto const &entry : fs::recursive_directory_iterator(path)) {
            if (++count > 10000) break;
            if (!entry.is_symlink() && entry.is_regular_file()) total += entry.file_size();
        }
        return total;
    }
    static lt::settings_pack settings() {
        lt::settings_pack s;
        s.set_str(lt::settings_pack::listen_interfaces, "0.0.0.0:0,[::]:0");
        s.set_str(lt::settings_pack::user_agent, "Shanhai-BT/1.0");
        // 与 qBittorrent 使用同组公开引导节点，避免单一节点失效后无法冷启动。
        s.set_str(lt::settings_pack::dht_bootstrap_nodes, "dht.libtorrent.org:25401,dht.transmissionbt.com:6881,router.bt.ouinet.work:6881");
        s.set_int(lt::settings_pack::alert_mask, lt::alert_category::storage | lt::alert_category::status | lt::alert_category::error);
        if (std::getenv("MB_BT_TEST_DEBUG")) s.set_int(lt::settings_pack::alert_mask, lt::alert_category::all);
        if (std::getenv("MB_BT_TEST_OFFLINE")) {
            s.set_int(lt::settings_pack::alert_mask, lt::alert_category::all);
            s.set_bool(lt::settings_pack::enable_dht, false);
            s.set_bool(lt::settings_pack::enable_lsd, false);
            s.set_bool(lt::settings_pack::enable_upnp, false);
            s.set_bool(lt::settings_pack::enable_natpmp, false);
        }
        return s;
    }
    static lt::session_params load_session(fs::path const &root) {
        lt::session_params params(settings());
        try {
            auto bytes = read_file(root / "session-state.bin");
            if (!bytes.empty()) params = lt::read_session_params(lt::span<char const>(bytes.data(), bytes.size()), lt::session::save_dht_state);
        } catch (...) { /* 节点缓存可重建，不影响已有下载和续传记录。 */ }
        params.settings = settings();
        return params;
    }
    void save_session(bool force = false) {
        auto now = std::chrono::steady_clock::now();
        if (!force && now - session_saved_at < std::chrono::seconds(30)) return;
        auto bytes = lt::write_session_params_buf(session.session_state(lt::session::save_dht_state), lt::session::save_dht_state);
        atomic_write(root / "session-state.bin", std::string(bytes.data(), bytes.size()));
        session_saved_at = now;
    }
    void checkpoint(std::string const &id, Task &task, bool force = false) {
        auto info = task.handle.torrent_file();
        if (!info) return;
        if (!task.metadata_saved) {
            lt::error_code error;
            auto metadata = lt::parse_magnet_uri(task.magnet, error);
            metadata.ti = std::make_shared<lt::torrent_info>(*info);
            auto bytes = lt::write_torrent_file_buf(metadata, lt::write_flags::allow_missing_piece_layer);
            atomic_write(root / (id + ".torrent"), std::string(bytes.data(), bytes.size()));
            task.metadata_saved = true;
        }
        auto status = task.handle.status();
        if (status.state == lt::torrent_status::checking_files || status.state == lt::torrent_status::checking_resume_data) return;
        auto now = std::chrono::steady_clock::now();
        if (!force && !(status.is_seeding && task.saved_done != status.total_done) && now - task.saved_at < std::chrono::seconds(5)) return;
        if (!force && task.saved_done == status.total_done && now - task.saved_at < std::chrono::seconds(30)) return;
        // 同步拿到带 info 字典的续传快照，不能依赖下一次 UI 轮询来接收保存回调。
        auto params = task.handle.get_resume_data(lt::torrent_handle::save_info_dict);
        auto bytes = lt::write_resume_data_buf(params);
        atomic_write(root / (id + ".resume"), std::string(bytes.data(), bytes.size()));
        task.saved_at = now; task.saved_done = status.total_done;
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
        }
    }
    std::string add(std::string const &magnet, bool downloading, bool paused) {
        if (magnet.size() > 65536 || magnet.rfind("magnet:?", 0) != 0)
            throw std::runtime_error("请输入完整的磁力链接");
        lt::error_code ec;
        auto p = lt::parse_magnet_uri(magnet, ec);
        if (ec || !(p.info_hashes.has_v1() || p.info_hashes.has_v2()))
            throw std::runtime_error("磁力链接缺少有效的资源哈希");
        auto expected = p.info_hashes;
        auto id = hash_string(expected);
        if (tasks.count(id)) return id;
        auto resume = root / (id + ".resume");
        if (fs::is_regular_file(resume)) {
            std::ifstream in(resume, std::ios::binary);
            std::string bytes((std::istreambuf_iterator<char>(in)), {});
            auto restored = lt::read_resume_data(lt::span<char const>(bytes.data(), bytes.size()), ec);
            if (!ec && matches(expected, restored.info_hashes)) p = std::move(restored);
        }
        // 旧版续传可能只有分片位图；用经过哈希校验的元数据缓存补回文件布局。
        if (!p.ti && fs::is_regular_file(root / (id + ".torrent"))) {
            try {
                auto cached = lt::load_torrent_file((root / (id + ".torrent")).string());
                if (cached.ti && matches(expected, cached.ti->info_hashes())) {
                    p.ti = cached.ti;
                    p.trackers.insert(p.trackers.end(), cached.trackers.begin(), cached.trackers.end());
                    if (p.merkle_trees.empty()) p.merkle_trees = std::move(cached.merkle_trees);
                }
            } catch (...) { /* 无效缓存不覆盖真实文件；继续通过网络获取元数据。 */ }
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
        auto &task = tasks.emplace(id, Task{magnet, handle, downloading, paused}).first->second;
        task.local_bytes = local_bytes(destination);
        return id;
    }
    // 只给宿主播放器使用：把文件偏移换算成种子的全局分片偏移。
    json stream_request(std::string const &id, Task &task, std::string const &action, json const &input) {
        auto info = task.handle.torrent_file();
        if (!info) throw std::runtime_error("文件列表尚未就绪，请稍后刷新");
        int number = input.at("index").get<int>();
        lt::file_index_t index(number);
        auto const &files = info->files();
        if (number < 0 || number >= files.num_files() || files.pad_file_at(index)
            || (files.file_flags(index) & lt::file_storage::flag_symlink) || files.file_size(index) <= 0)
            throw std::runtime_error("无法播放这个下载文件");
        auto length = files.file_size(index);
        auto status = task.handle.status();
        bool checking = status.state == lt::torrent_status::checking_files || status.state == lt::torrent_status::checking_resume_data;
        if (status.errc) throw std::runtime_error(status.errc.message());
        if (action == "streamInfo") {
            auto name = fs::path(files.file_path(index));
            if (name.is_absolute()) throw std::runtime_error("种子包含不安全的文件路径");
            for (auto const &part : name) if (part == "..") throw std::runtime_error("种子包含不安全的文件路径");
            bool complete = !checking && task.handle.file_progress(lt::torrent_handle::piece_granularity).at(number) == length;
            return {{"size", length}, {"file", (fs::path(id) / name).string()}, {"start", !complete && (!task.downloading || task.paused)}};
        }
        auto offset = input.at("offset").get<std::int64_t>();
        if (offset < 0 || offset >= length) throw std::runtime_error("播放请求超出文件范围");
        if (checking) return {{"length", 0}};
        auto global = files.file_offset(index) + offset;
        auto piece_size = info->piece_length();
        lt::piece_index_t piece(int(global / piece_size));
        if (task.handle.have_piece(piece)) return {{"length", std::min(length - offset, piece_size - global % piece_size)}};
        if (task.paused) throw std::runtime_error("下载已暂停");
        // 请求只提升眼前的分片，避免拖动以后继续优先获取旧位置的大段数据。
        auto now = std::chrono::steady_clock::now();
        for (auto it = task.stream_deadlines.begin(); it != task.stream_deadlines.end();) {
            if (now - it->second >= std::chrono::seconds(2) || task.handle.have_piece(it->first)) {
                task.handle.reset_piece_deadline(it->first);
                it = task.stream_deadlines.erase(it);
            } else ++it;
        }
        if (!task.stream_deadlines.count(piece) && task.stream_deadlines.size() < 8) {
            task.handle.set_piece_deadline(piece, 0);
            task.stream_deadlines.emplace(piece, now);
        }
        return {{"length", 0}};
    }
    json snapshot(std::string const &id) {
        auto &task = tasks.at(id);
        auto status = task.handle.status();
        json result = {{"id", id}, {"magnet", task.magnet}, {"name", status.name},
            {"downloaded", status.total_done}, {"downloadRate", status.download_payload_rate},
            {"uploadRate", status.upload_payload_rate}, {"peers", status.num_peers},
            {"savePath", status.save_path}, {"files", json::array()}};
        bool checking = status.state == lt::torrent_status::checking_files || status.state == lt::torrent_status::checking_resume_data;
        std::string state = !status.has_metadata ? (task.local_bytes > 0 ? "restoring" : "metadata") : checking ? "checking" : task.downloading ? "downloading" : "ready";
        result["localBytes"] = task.local_bytes;
        if (!status.has_metadata) result["metadataWaitSeconds"] = std::chrono::duration_cast<std::chrono::seconds>(std::chrono::steady_clock::now() - task.added_at).count();
        if (checking) result["checkProgress"] = status.progress;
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
                bool regular = !(files.file_flags(index) & lt::file_storage::flag_symlink);
                if (regular && files.file_size(index) > 0) file["streamable"] = true;
                if (!checking && regular && done == files.file_size(index) && fs::is_regular_file(path)) file["path"] = path.string();
                result["files"].push_back(file);
            }
            result["size"] = total_size;
            result["progress"] = total_size > 0 ? double(complete) / total_size : 1.0;
            if (complete >= total_size && !checking) state = "complete";
            checkpoint(id, task);
        }
        if (task.paused && state != "complete") state = "paused";
        if (status.errc) { state = "error"; result["error"] = status.errc.message(); }
        result["state"] = state;
        return result;
    }
public:
    explicit Engine(char const *directory, char const *download_directory = nullptr) : root(fs::absolute(directory)), downloads(download_directory ? fs::absolute(download_directory) : root / "downloads"), session(load_session(root)) {
        fs::create_directories(root);
        auto state = root / "tasks.json";
        if (fs::exists(state)) {
            std::ifstream input(state); auto data = json::parse(input);
            for (auto const &item : data) add(item.at("magnet"), item.value("downloading", false), item.value("paused", false));
        }
    }
    ~Engine() {
        for (auto &[id, task] : tasks) { try { checkpoint(id, task, true); } catch (...) {} }
        try { save_session(true); } catch (...) {}
    }
    json request(json const &input) {
        alerts();
        save_session();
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
        if (action == "streamInfo" || action == "streamRange") return stream_request(id, task, action, input);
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
        } else if (action == "pause") {
            task.paused = true; task.handle.clear_piece_deadlines(); task.stream_deadlines.clear();
            task.handle.pause(); save();
        }
        else if (action == "remove") {
            session.remove_torrent(task.handle);
            tasks.erase(id); save();
            return {{"removed", true}};
        } else if (action != "status" && action != "inspect") throw std::runtime_error("不支持的下载操作");
        if (action == "inspect") {
            if (!task.paused && !task.handle.status().has_metadata && std::chrono::steady_clock::now() - task.announced_at >= std::chrono::seconds(15)) {
                task.handle.force_dht_announce(); task.handle.force_reannounce(); task.announced_at = std::chrono::steady_clock::now();
            }
            save();
        }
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
