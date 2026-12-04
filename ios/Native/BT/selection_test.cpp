// 本地做种回归：只下载选择的文件，断开时真实停止，重启后保留范围和暂停状态。
#include "mb_torrent.h"
#include "json.hpp"
#include <libtorrent/create_torrent.hpp>
#include <libtorrent/load_torrent.hpp>
#include <libtorrent/magnet_uri.hpp>
#include <libtorrent/session.hpp>
#include <cassert>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <thread>

using json = nlohmann::json;
namespace fs = std::filesystem;
namespace lt = libtorrent;
using namespace std::chrono_literals;

static json request(void *engine, json const &query) {
    auto response = mb_torrent_request(engine, query.dump().c_str());
    auto result = json::parse(response);
    mb_torrent_free(response);
    if (result.contains("error")) throw std::runtime_error(result["error"].get<std::string>());
    return result["value"];
}

int main(int argc, char **argv) {
    if (argc != 2) return 2;
    setenv("MB_BT_TEST_OFFLINE", "1", 1);
    fs::path root(argv[1]), seed_root = root / "seed", client_root = root / "client", downloads = root / "downloads";
    fs::create_directories(seed_root / "fixture");
    constexpr int selected = 4;
    constexpr int size = 2 * 1024 * 1024;
    lt::file_storage files;
    for (int index = 0; index < 10; ++index) {
        auto name = "fixture/" + std::to_string(index) + ".bin";
        std::string bytes(size, char('a' + index));
        std::ofstream(seed_root / name, std::ios::binary).write(bytes.data(), bytes.size());
        files.add_file(name, size);
    }
    lt::create_torrent creator(files, 16384, lt::create_torrent::v1_only);
    lt::set_piece_hashes(creator, seed_root.string());
    auto data = creator.generate_buf();
    auto parameters = lt::load_torrent_buffer(data);
    parameters.save_path = seed_root.string();
    parameters.flags &= ~(lt::torrent_flags::paused | lt::torrent_flags::auto_managed);
    parameters.flags |= lt::torrent_flags::seed_mode;
    lt::settings_pack settings;
    settings.set_str(lt::settings_pack::listen_interfaces, "127.0.0.1:0");
    settings.set_bool(lt::settings_pack::enable_dht, false);
    settings.set_bool(lt::settings_pack::enable_lsd, false);
    settings.set_bool(lt::settings_pack::enable_upnp, false);
    settings.set_bool(lt::settings_pack::enable_natpmp, false);
    lt::session seed(settings);
    auto handle = seed.add_torrent(parameters);
    handle.set_upload_limit(96 * 1024);
    for (int attempt = 0; attempt < 100 && !seed.listen_port(); ++attempt) std::this_thread::sleep_for(50ms);
    assert(seed.listen_port());
    auto magnet = lt::make_magnet_uri(*parameters.ti) + "&x.pe=127.0.0.1:" + std::to_string(seed.listen_port());

    auto engine = mb_torrent_open_with_network_gate(client_root.c_str(), downloads.c_str(), 0);
    assert(engine);
    auto preview = request(engine, {{"action", "inspect"}, {"magnet", magnet}});
    auto id = preview["id"];
    auto status = [&] { return request(engine, {{"action", "status"}, {"id", id}}); };
    auto wait = [&](char const *stage, auto predicate) -> json {
        for (int attempt = 0; attempt < 1200; ++attempt) {
            auto value = status();
            if (predicate(value)) return value;
            std::this_thread::sleep_for(50ms);
        }
        throw std::runtime_error(std::string(stage) + ": " + status().dump());
    };
    preview = wait("metadata", [](auto const &value) { return value["files"].size() == 10; });
    assert(preview["downloaded"] == 0 && request(engine, {{"action", "list"}}).empty());
    request(engine, {{"action", "start"}, {"magnet", magnet}, {"index", selected}});
    auto first = wait("first transfer", [](auto const &value) { return value["downloaded"] > 0; });
    assert(first["downloaded"] < size && first["size"] == size);
    auto stopped = [&](std::string expected) {
        auto before = status();
        std::this_thread::sleep_for(900ms);
        auto after = status();
        assert(after["state"] == expected && after["peers"] == 0 && after["downloadRate"] == 0);
        assert(before["downloaded"] == after["downloaded"]);
    };
    request(engine, {{"action", "pause"}, {"id", id}});
    try {
        request(engine, {{"action", "streamInfo"}, {"id", id}, {"index", selected}});
        assert(false && "opening playback must not resume a manually paused transfer");
    } catch (std::runtime_error const &error) {
        assert(std::string(error.what()).find("已暂停") != std::string::npos);
    }
    stopped("paused");
    auto pausedBytes = status()["downloaded"];
    request(engine, {{"action", "resume"}, {"id", id}});
    wait("resume after pause", [&](auto const &value) { return value["downloaded"] > pausedBytes; });
    request(engine, {{"action", "network"}, {"blocked", true}});
    request(engine, {{"action", "resume"}, {"id", id}});
    stopped("waitingForWiFi");
    request(engine, {{"action", "pauseAll"}});
    request(engine, {{"action", "network"}, {"blocked", false}});
    stopped("paused");
    mb_torrent_close(engine);

    engine = mb_torrent_open_with_network_gate(client_root.c_str(), downloads.c_str(), 0);
    assert(engine);
    stopped("paused");
    request(engine, {{"action", "resume"}, {"id", id}});
    request(engine, {{"action", "execution"}, {"blocked", true}});
    stopped("waitingForApp");
    request(engine, {{"action", "execution"}, {"blocked", false}});
    auto complete = wait("complete after relaunch", [](auto const &value) { return value["state"] == "complete"; });
    assert(complete["size"] == size && complete["downloaded"] == size);
    for (int index = 0; index < 10; ++index) {
        auto const &file = complete["files"][index];
        assert(file["selected"] == (index == selected));
        assert(file["downloaded"] == (index == selected ? size : 0));
    }
    std::ifstream input(complete["files"][selected]["path"].get<std::string>(), std::ios::binary);
    assert(std::string(std::istreambuf_iterator<char>(input), {}) == std::string(size, char('a' + selected)));
    mb_torrent_close(engine);

    // 只缺最后一片。离线时应准确显示等待，做种端恢复后自动补齐。
    auto partial = root / "partial";
    auto filename = id.get<std::string>() + ".torrent";
    fs::create_directories(partial);
    fs::copy_file(client_root / filename, partial / filename);
    auto path = partial / "downloads" / id.get<std::string>() / "fixture" / "4.bin";
    fs::create_directories(path.parent_path());
    auto damaged = std::string(size, char('a' + selected));
    damaged.back() = '?';
    std::ofstream(path, std::ios::binary).write(damaged.data(), damaged.size());
    handle.pause();
    engine = mb_torrent_open(partial.c_str());
    assert(engine);
    request(engine, {{"action", "start"}, {"magnet", magnet}, {"index", selected}});
    auto stalled = wait("missing final piece", [](auto const &value) { return value["state"] == "stalled"; });
    assert(stalled["progress"] >= 0.99 && stalled["progress"] < 1 && stalled["downloadRate"] == 0);
    handle.resume();
    request(engine, {{"action", "resume"}, {"id", id}});
    assert(wait("final piece available", [](auto const &value) { return value["state"] == "complete"; })["downloaded"] == size);
    mb_torrent_close(engine);
    std::cout << "PASS: one of ten files, pause, Wi-Fi and background gates, restart and 99% recovery\n";
}
