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
#include <algorithm>
#include <filesystem>
#include <fstream>
#include <map>
#include <optional>
#include <set>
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
    std::optional<std::set<int>> selection; // 无选择范围表示整条磁力，预览由 downloading 区分。
    std::int64_t last_progress = -1;
    std::chrono::steady_clock::time_point progress_at = std::chrono::steady_clock::now();
};

class Engine {
    fs::path root;
    fs::path downloads;
    lt::session session;
    std::map<std::string, Task> tasks;
    bool network_blocked;
    bool execution_suspended = false;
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
        // 短暂停止或 Wi-Fi 重连时，避免已知节点按默认间隔等待一分钟才重试。
        s.set_int(lt::settings_pack::min_reconnect_time, 10);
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
        for (auto const &[id, task] : tasks) {
            if (!task.downloading) continue;
            json entry = {{"magnet", task.magnet}, {"downloading", task.downloading}, {"paused", task.paused}};
            if (task.selection) entry["selection"] = *task.selection;
            data.push_back(std::move(entry));
        }
        atomic_write(root / "tasks.json", data.dump());
    }
    void alerts() {
        std::vector<lt::alert *> events; session.pop_alerts(&events);
        for (auto event : events) {
            if (std::getenv("MB_BT_TEST_DEBUG")) std::cerr << event->message() << std::endl;
        }
    }
    static std::vector<lt::download_priority_t> priorities(lt::torrent_info const &info, bool downloading,
                                                         std::optional<std::set<int>> const &selection) {
        std::vector<lt::download_priority_t> result(info.num_files(), lt::dont_download);
        for (auto index : info.files().file_range()) {
            if (downloading && !info.files().pad_file_at(index) && (!selection || selection->count(int(index))))
                result[int(index)] = lt::default_priority;
        }
        return result;
    }
    std::string add(std::string const &magnet, bool downloading, bool paused, std::optional<std::set<int>> selection = {}, bool recovering = false) {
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
        if (!recovering && fs::is_regular_file(resume)) {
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
        if (downloads.filename() == ".transfers") {
            auto previous = downloads.parent_path() / id;
            if (!fs::exists(destination) && fs::is_directory(fs::symlink_status(previous))) {
                fs::create_directories(downloads);
                fs::rename(previous, destination);
            }
        }
        fs::create_directories(destination);
        p.save_path = destination.string();
        p.flags &= ~lt::torrent_flags::auto_managed;
        p.flags &= ~lt::torrent_flags::paused;
        if (paused && !recovering) p.flags |= lt::torrent_flags::paused;
        if (recovering) p.flags |= lt::torrent_flags::stop_when_ready;
        if (!downloading) p.flags |= lt::torrent_flags::default_dont_download;
        else p.flags &= ~lt::torrent_flags::default_dont_download;
        if (selection && !p.ti) p.flags |= lt::torrent_flags::default_dont_download;
        if (p.ti) p.file_priorities = priorities(*p.ti, downloading, selection);
        auto handle = session.add_torrent(std::move(p), ec);
        if (ec) throw std::runtime_error("无法添加下载：" + ec.message());
        auto &task = tasks.emplace(id, Task{magnet, handle, downloading, paused}).first->second;
        task.selection = std::move(selection);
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
            if (!complete && task.paused) throw std::runtime_error("下载已暂停，请先继续下载");
            bool selected = task.downloading && (!task.selection || task.selection->count(number));
            return {{"size", length}, {"file", (fs::path(id) / name).string()}, {"start", !complete && !selected}};
        }
        auto offset = input.at("offset").get<std::int64_t>();
        if (offset < 0 || offset >= length) throw std::runtime_error("播放请求超出文件范围");
        if (checking) return {{"length", 0}};
        auto global = files.file_offset(index) + offset;
        auto piece_size = info->piece_length();
        lt::piece_index_t piece(int(global / piece_size));
        if (task.handle.have_piece(piece)) return {{"length", std::min(length - offset, piece_size - global % piece_size)}};
        if (task.paused) throw std::runtime_error("下载已暂停");
        if (network_blocked || execution_suspended) return {{"length", 0}};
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
        bool stopped = task.paused || network_blocked || execution_suspended;
        json result = {{"id", id}, {"magnet", task.magnet}, {"name", status.name},
            {"downloaded", status.total_done}, {"downloadRate", stopped ? 0 : status.download_payload_rate},
            {"uploadRate", stopped ? 0 : status.upload_payload_rate}, {"peers", status.num_peers},
            {"transferRequested", task.downloading},
            {"savePath", status.save_path}, {"files", json::array()}};
        if (task.selection) result["selection"] = *task.selection;
        bool checking = status.state == lt::torrent_status::checking_files || status.state == lt::torrent_status::checking_resume_data;
        std::string state = !status.has_metadata ? (task.local_bytes > 0 ? "restoring" : "metadata") : checking ? "checking" : task.downloading ? "downloading" : "ready";
        result["localBytes"] = task.local_bytes;
        if (!status.has_metadata) {
            if (network_blocked && !task.downloading) result["message"] = "连接 Wi-Fi 后获取文件列表";
            else result["metadataWaitSeconds"] = std::chrono::duration_cast<std::chrono::seconds>(std::chrono::steady_clock::now() - task.added_at).count();
        }
        if (checking) result["checkProgress"] = status.progress;
        auto info = task.handle.torrent_file();
        if (info) {
            if (task.selection && (task.handle.flags() & lt::torrent_flags::default_dont_download)) {
                task.handle.unset_flags(lt::torrent_flags::default_dont_download);
                task.handle.prioritize_files(priorities(*info, task.downloading, task.selection));
            }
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
                bool selected = task.downloading && (!task.selection || task.selection->count(int(index)));
                if (!task.downloading || selected) { complete += done; total_size += files.file_size(index); }
                auto path = downloads / id / relative;
                json file = {{"index", static_cast<int>(index)}, {"name", name}, {"size", files.file_size(index)}, {"downloaded", done}, {"selected", selected}};
                bool regular = !(files.file_flags(index) & lt::file_storage::flag_symlink);
                if (regular && files.file_size(index) > 0) file["streamable"] = true;
                if (!checking && regular && done == files.file_size(index) && fs::is_regular_file(path)) file["path"] = path.string();
                result["files"].push_back(file);
            }
            result["size"] = total_size;
            result["downloaded"] = complete;
            result["progress"] = total_size > 0 ? double(complete) / total_size : 1.0;
            if (complete >= total_size && !checking) state = "complete";
            checkpoint(id, task);
        }
        auto now = std::chrono::steady_clock::now();
        if (task.last_progress != status.total_done || stopped || status.download_payload_rate > 0) {
            task.last_progress = status.total_done;
            task.progress_at = now;
        }
        if (state != "complete" && task.paused && !checking) state = "paused";
        else if (state != "complete" && task.downloading && network_blocked) state = "waitingForWiFi";
        else if (state != "complete" && task.downloading && execution_suspended) state = "waitingForApp";
        else if (state == "downloading" && now - task.progress_at >= std::chrono::seconds(30)) {
            state = "stalled";
            result["message"] = status.num_peers == 0 ? "暂未连上资源节点，正在继续查找" : "暂未收到剩余分片，正在等待节点上传";
            if (now - task.announced_at >= std::chrono::seconds(60)) {
                task.handle.force_dht_announce(); task.handle.force_reannounce(); task.announced_at = now;
            }
        }
        if (status.errc) { state = "error"; result["error"] = status.errc.message(); }
        result["state"] = state;
        return result;
    }
public:
    explicit Engine(char const *directory, char const *download_directory = nullptr, bool blocked = false) : root(fs::absolute(directory)), downloads(download_directory ? fs::absolute(download_directory) : root / "downloads"), session(load_session(root)), network_blocked(blocked) {
        if (network_blocked) session.pause();
        fs::create_directories(root);
        auto state = root / "tasks.json";
        if (fs::exists(state)) {
            std::ifstream input(state); auto data = json::parse(input);
            for (auto const &item : data) {
                if (!item.value("downloading", false)) {
                    // Old previews could leave empty hash folders in Files.
                    if (downloads.filename() == ".transfers") {
                        lt::error_code parse_error;
                        auto params = lt::parse_magnet_uri(item.at("magnet").get<std::string>(), parse_error);
                        if (!parse_error && (params.info_hashes.has_v1() || params.info_hashes.has_v2())) {
                            auto previous = downloads.parent_path() / hash_string(params.info_hashes);
                            std::error_code disk_error;
                            if (fs::is_directory(fs::symlink_status(previous, disk_error)) && fs::is_empty(previous, disk_error))
                                fs::remove(previous, disk_error);
                        }
                    }
                    continue;
                }
                std::optional<std::set<int>> selection;
                if (item.contains("selection")) selection = item.at("selection").get<std::set<int>>();
                add(item.at("magnet"), true, item.value("paused", false), std::move(selection));
            }
        }
    }
    ~Engine() {
        for (auto &[id, task] : tasks) { try { checkpoint(id, task, true); } catch (...) {} }
        try { save_session(true); } catch (...) {}
    }
    json request(json const &input) {
        alerts();
        auto action = input.at("action").get<std::string>();
        if (action != "execution") save_session();
        if (action == "network" || action == "execution") {
            if (action == "network") network_blocked = input.at("blocked").get<bool>();
            else execution_suspended = input.at("blocked").get<bool>();
            if (network_blocked || execution_suspended) {
                session.pause();
                (void)session.is_paused();
                bool checkpoint_failed = false;
                for (auto &[id, task] : tasks) {
                    task.handle.clear_piece_deadlines(); task.stream_deadlines.clear();
                    if (task.downloading && (action == "network" || !task.paused)) {
                        try { checkpoint(id, task, true); } catch (...) { checkpoint_failed = true; }
                    }
                }
                if (action == "execution" && checkpoint_failed) throw std::runtime_error("无法保存后台下载进度");
            } else session.resume();
            return nullptr;
        }
        if (action == "pauseAll") {
            for (auto &[id, task] : tasks) if (task.downloading) {
                task.paused = true;
                task.handle.clear_piece_deadlines(); task.stream_deadlines.clear();
                task.handle.pause();
            }
            save();
            for (auto &[id, task] : tasks) if (task.downloading) checkpoint(id, task, true);
            return nullptr;
        }
        if (action == "list") {
            json result = json::array();
            for (auto const &[id, task] : tasks) if (task.downloading) result.push_back(snapshot(id));
            return result;
        }
        std::string id = input.value("id", "");
        if (action == "recover") {
            // 恢复只使用经过 info-hash 校验的本地种子；校验结束自动暂停，不重新下载。
            if (id.size() != 40 && id.size() != 64) throw std::runtime_error("无效的恢复任务");
            if (id.find_first_not_of("0123456789abcdef") != std::string::npos) throw std::runtime_error("无效的恢复任务");
            auto magnet = std::string("magnet:?xt=urn:") + (id.size() == 40 ? "btih:" : "btmh:1220") + id;
            lt::error_code parse_error;
            auto expected = lt::parse_magnet_uri(magnet, parse_error);
            auto cached = lt::load_torrent_file((root / (id + ".torrent")).string());
            if (parse_error || !cached.ti || !matches(expected.info_hashes, cached.ti->info_hashes()) || local_bytes(downloads / id) == 0)
                throw std::runtime_error("恢复文件与种子不匹配，未开始下载");
            std::set<int> present;
            for (auto index : cached.ti->files().file_range()) {
                auto const &files = cached.ti->files();
                auto relative = fs::path(files.file_path(index));
                if (relative.is_absolute()) throw std::runtime_error("恢复文件路径无效");
                for (auto const &part : relative) if (part == "..") throw std::runtime_error("恢复文件路径无效");
                if (!files.pad_file_at(index) && !(files.file_flags(index) & lt::file_storage::flag_symlink)
                    && fs::is_regular_file(fs::symlink_status(downloads / id / relative))) present.insert(int(index));
            }
            if (present.empty()) throw std::runtime_error("没有找到可恢复的本地文件");
            if (tasks.count(id)) { session.remove_torrent(tasks.at(id).handle); tasks.erase(id); }
            // 不信任旧续传位图；添加时就设置 stop_when_ready，避免校验结束和暂停之间偷偷联网。
            add(magnet, true, true, present, true);
            save();
            return snapshot(id);
        }
        if (action == "inspect" || action == "start") {
            if (input.contains("magnet")) id = add(input.at("magnet"), action == "start" && !input.contains("index"), false);
        }
        if (!tasks.count(id)) throw std::runtime_error("下载任务不存在");
        auto &task = tasks.at(id);
        if (action == "streamInfo" || action == "streamRange") return stream_request(id, task, action, input);
        if (action == "start" || action == "resume") {
            auto metadata = task.handle.torrent_file();
            auto selected = task.selection;
            if (input.contains("index")) {
                int index = input.at("index").get<int>();
                if (!metadata || index < 0 || index >= metadata->num_files() || metadata->files().pad_file_at(lt::file_index_t(index))
                    || (metadata->files().file_flags(lt::file_index_t(index)) & lt::file_storage::flag_symlink))
                    throw std::runtime_error("没有找到要下载的文件");
                if (!task.downloading) selected.emplace();
                if (selected) selected->insert(index);
            } else if (action == "start") selected.reset();
            if (!task.downloading) {
                // 元数据任务会被 peer 标记为不需要内容；重建传输句柄，清掉旧的 finished/peer 退避状态。
                lt::error_code restart_error;
                auto parameters = lt::parse_magnet_uri(task.magnet, restart_error);
                if (restart_error) throw std::runtime_error(restart_error.message());
                if (metadata) {
                    parameters.ti = std::make_shared<lt::torrent_info>(*metadata);
                    auto available = task.handle.get_resume_data();
                    parameters.peers.insert(parameters.peers.end(), available.peers.begin(), available.peers.end());
                    if (parameters.peers.size() > 128) parameters.peers.resize(128);
                }
                parameters.save_path = (downloads / id).string();
                parameters.flags &= ~(lt::torrent_flags::auto_managed | lt::torrent_flags::paused | lt::torrent_flags::default_dont_download);
                if (metadata) parameters.file_priorities = priorities(*metadata, true, selected);
                session.remove_torrent(task.handle);
                task.handle = session.add_torrent(std::move(parameters), restart_error);
                if (restart_error) throw std::runtime_error(restart_error.message());
            }
            bool change_priorities = task.downloading && task.selection != selected;
            task.selection = std::move(selected);
            task.downloading = true; task.paused = false;
            task.progress_at = std::chrono::steady_clock::now();
            if (metadata && change_priorities) task.handle.prioritize_files(priorities(*metadata, true, task.selection));
            task.handle.resume();
            lt::error_code peer_error;
            auto parameters = lt::parse_magnet_uri(task.magnet, peer_error);
            if (!peer_error) for (auto const &peer : parameters.peers) task.handle.connect_peer(peer);
            if (!network_blocked && !execution_suspended) {
                task.handle.force_dht_announce();
                task.handle.force_reannounce();
            }
            save();
        } else if (action == "pause") {
            task.paused = true; task.handle.clear_piece_deadlines(); task.stream_deadlines.clear();
            task.handle.pause(); save(); checkpoint(id, task, true);
        }
        else if (action == "remove") {
            auto magnet = task.magnet;
            auto selection = task.selection;
            auto hashes = task.handle.info_hashes();
            task.paused = true; task.handle.pause(); checkpoint(id, task, true); save();
            session.remove_torrent(task.handle, lt::session::delete_files);
            try {
                bool deleted = false;
                auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(30);
                while (!deleted && std::chrono::steady_clock::now() < deadline) {
                    session.wait_for_alert(std::chrono::milliseconds(100));
                    std::vector<lt::alert *> events; session.pop_alerts(&events);
                    for (auto event : events) {
                        if (auto success = lt::alert_cast<lt::torrent_deleted_alert>(event); success && matches(hashes, success->info_hashes))
                            deleted = true;
                        if (auto failure = lt::alert_cast<lt::torrent_delete_failed_alert>(event); failure && matches(hashes, failure->info_hashes)) {
                            // 只有元数据、尚未创建 storage 时，上游用空 error 的 failed alert 确认移除。
                            if (!failure->error) deleted = true;
                            else throw std::runtime_error("删除下载文件失败：" + failure->error.message());
                        }
                    }
                }
                if (!deleted) throw std::runtime_error("删除文件尚未完成，请稍后重试");
                fs::remove_all(downloads / id);
                fs::remove(root / (id + ".resume"));
                fs::remove(root / (id + ".torrent"));
                tasks.erase(id); save();
                return {{"removed", true}};
            } catch (...) {
                // 删除失败时保留可重试的暂停记录，不能向插件谎报删除成功。
                tasks.erase(id);
                add(magnet, true, true, selection);
                save();
                throw;
            }
        } else if (action != "status" && action != "inspect") throw std::runtime_error("不支持的下载操作");
        if (action == "inspect") {
            if (!network_blocked && !execution_suspended && !task.paused && !task.handle.status().has_metadata && std::chrono::steady_clock::now() - task.announced_at >= std::chrono::seconds(15)) {
                task.handle.force_dht_announce(); task.handle.force_reannounce(); task.announced_at = std::chrono::steady_clock::now();
            }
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
extern "C" void *mb_torrent_open_with_network_gate(char const *directory, char const *downloads, int blocked) {
    try { return new Engine(directory, downloads, blocked != 0); } catch (...) { return nullptr; }
}
extern "C" char *mb_torrent_request(void *engine, char const *request) {
    try { return strdup(json({{"value", static_cast<Engine *>(engine)->request(json::parse(request))}}).dump().c_str()); }
    catch (std::exception const &e) { return strdup(json({{"error", e.what()}}).dump().c_str()); }
}
extern "C" void mb_torrent_free(char *value) { std::free(value); }
extern "C" void mb_torrent_close(void *engine) { delete static_cast<Engine *>(engine); }
