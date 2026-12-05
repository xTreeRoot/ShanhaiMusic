// 在本机建立独立做种端，验证元数据、下载、校验和重启恢复，不依赖公网资源。
#include "mb_torrent.h"
#include "json.hpp"
#include <libtorrent/session.hpp>
#include <libtorrent/create_torrent.hpp>
#include <libtorrent/magnet_uri.hpp>
#include <libtorrent/torrent_info.hpp>
#include <libtorrent/load_torrent.hpp>
#include <libtorrent/torrent_status.hpp>
#include <fstream>
#include <filesystem>
#include <thread>
#include <iostream>
#include <cassert>

using json = nlohmann::json;
namespace lt = libtorrent;
namespace fs = std::filesystem;
using namespace std::chrono_literals;

static json request(void *engine, json const &query) {
    auto response = mb_torrent_request(engine, query.dump().c_str());
    auto result = json::parse(response); mb_torrent_free(response);
    if (result.contains("error")) throw std::runtime_error(result["error"]);
    return result["value"];
}

int main(int argc, char **argv) {
    if (argc != 2) return 2;
    setenv("MB_BT_TEST_OFFLINE", "1", 1);
    fs::path root(argv[1]); fs::create_directories(root / "seed");
    std::string payload(131072, 'x');
    for (int i = 0; i < int(payload.size()); ++i) payload[i] = char(i % 251);
    { std::ofstream file(root / "seed/fixture.bin", std::ios::binary); file.write(payload.data(), payload.size()); }
    lt::file_storage storage; storage.add_file("fixture.bin", payload.size());
    lt::create_torrent creator(storage, 16384, lt::create_torrent::v1_only);
    lt::set_piece_hashes(creator, (root / "seed").string());
    auto buffer = creator.generate_buf();
    auto parsed = lt::load_torrent_buffer(lt::span<char const>(buffer.data(), buffer.size()));
    auto info = parsed.ti;
    lt::settings_pack settings;
    settings.set_str(lt::settings_pack::listen_interfaces, "127.0.0.1:0");
    settings.set_bool(lt::settings_pack::enable_dht, false);
    settings.set_bool(lt::settings_pack::enable_lsd, false);
    settings.set_bool(lt::settings_pack::enable_upnp, false);
    settings.set_bool(lt::settings_pack::enable_natpmp, false);
    lt::session seed(settings);
    lt::add_torrent_params params; params.ti = info; params.save_path = (root / "seed").string();
    params.flags |= lt::torrent_flags::seed_mode;
    params.flags &= ~(lt::torrent_flags::paused | lt::torrent_flags::auto_managed);
    auto handle = seed.add_torrent(params);
    for (int i = 0; i < 100 && !handle.status().is_seeding; ++i) std::this_thread::sleep_for(50ms);
    std::cerr << "seed ready " << handle.status().is_seeding << std::endl;
    for (int i = 0; i < 100 && seed.listen_port() == 0; ++i) std::this_thread::sleep_for(50ms);
    auto magnet = lt::make_magnet_uri(*info) + "&x.pe=127.0.0.1:" + std::to_string(seed.listen_port());
    auto engine = mb_torrent_open((root / "client").c_str());
    assert(engine);
    auto status = request(engine, {{"action", "inspect"}, {"magnet", magnet}});
    auto id = status["id"];
    for (int i = 0; i < 300 && status["files"].empty(); ++i) {
        std::this_thread::sleep_for(50ms); status = request(engine, {{"action", "status"}, {"id", id}});
    }
    if (status["files"].empty()) { std::cerr << status.dump() << '\n'; return 3; }
    assert(status["downloaded"] == 0);
    request(engine, {{"action", "start"}, {"id", id}});
    for (int i = 0; i < 600; ++i) {
        std::this_thread::sleep_for(50ms); status = request(engine, {{"action", "status"}, {"id", id}});
        if (status["state"] == "complete") break;
    }
    if (status["state"] != "complete") { std::cerr << status.dump() << '\n'; return 4; }
    std::ifstream completed(status["files"][0]["path"].get<std::string>(), std::ios::binary);
    std::string downloaded((std::istreambuf_iterator<char>(completed)), {});
    assert(downloaded == payload);
    mb_torrent_close(engine);
    engine = mb_torrent_open((root / "client").c_str());
    assert(engine);
    auto list = request(engine, {{"action", "list"}});
    assert(list.size() == 1);
    request(engine, {{"action", "pause"}, {"id", id}});
    request(engine, {{"action", "remove"}, {"id", id}});
    assert(!fs::exists(root / "client/downloads" / id.get<std::string>()));
    assert(!fs::exists(root / "client" / (id.get<std::string>() + ".resume")));
    assert(!fs::exists(root / "client" / (id.get<std::string>() + ".torrent")));
    mb_torrent_close(engine);
    std::cout << "PASS: metadata-only, local P2P download, byte verification, restart, pause and destructive removal\n";
}
