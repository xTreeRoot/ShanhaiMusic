// 在本机建立独立做种端，验证元数据、下载、校验和重启恢复，不依赖公网资源。
#include "mb_torrent.h"
#include "json.hpp"
#include <libtorrent/session.hpp>
#include <libtorrent/create_torrent.hpp>
#include <libtorrent/magnet_uri.hpp>
#include <libtorrent/torrent_info.hpp>
#include <libtorrent/load_torrent.hpp>
#include <libtorrent/torrent_status.hpp>
#include <libtorrent/read_resume_data.hpp>
#include <libtorrent/write_resume_data.hpp>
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
    if (argc < 2 || argc > 4) return 2;
    bool serve_fixture = argc >= 3 && std::string(argv[2]) == "--seed";
    bool video_fixture = serve_fixture && argc == 4;
    setenv("MB_BT_TEST_OFFLINE", "1", 1);
    fs::path root(argv[1]); fs::create_directories(root / "seed");
    std::string payload(serve_fixture ? 44 + 96000 * 20 : 131072, 'x');
    for (int i = 0; i < int(payload.size()); ++i) payload[i] = char(i % 251);
    auto name = video_fixture ? "fixture.mp4" : serve_fixture ? "fixture.wav" : "fixture.bin";
    if (video_fixture) {
        std::ifstream media(argv[3], std::ios::binary);
        payload.assign(std::istreambuf_iterator<char>(media), {});
        if (payload.empty()) return 2;
    } else if (serve_fixture) {
        // PCM 48 kHz mono, enough to start VLC and seek while the seed is rate limited.
        payload.replace(0, 44, "RIFF\0\0\0\0WAVEfmt \x10\0\0\0\1\0\1\0\x80\xbb\0\0\0\x77\1\0\2\0\x10\0data\0\0\0\0", 44);
        auto le = [&](int offset, unsigned value) {
            for (int i = 0; i < 4; ++i) payload[offset + i] = char(value >> (8 * i));
        };
        le(4, payload.size() - 8); le(40, payload.size() - 44);
    }
    { std::ofstream file(root / "seed" / name, std::ios::binary); file.write(payload.data(), payload.size()); }
    lt::file_storage storage; storage.add_file(name, payload.size());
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
    if (serve_fixture) {
        assert(handle.status().is_seeding && seed.listen_port() > 0);
        handle.set_upload_limit(128 * 1024);
        std::cout << magnet << std::endl;
        std::cin.get(); // stdin closes with the process that owns this fixture.
        return 0;
    }
    auto engine = mb_torrent_open((root / "client").c_str());
    assert(engine);
    auto status = request(engine, {{"action", "inspect"}, {"magnet", magnet}});
    auto id = status["id"];
    for (int i = 0; i < 300 && status["files"].empty(); ++i) {
        std::this_thread::sleep_for(50ms); status = request(engine, {{"action", "status"}, {"id", id}});
    }
    if (status["files"].empty()) { std::cerr << status.dump() << '\n'; return 3; }
    assert(status["downloaded"] == 0);
    auto stream = request(engine, {{"action", "streamInfo"}, {"id", id}, {"index", 0}});
    assert(stream["size"] == payload.size() && stream["start"] == true);
    assert(request(engine, {{"action", "streamRange"}, {"id", id}, {"index", 0}, {"offset", 1}})["length"] == 0);
    // 拿到文件列表就必须保存元数据，不能等下一次请求才消费异步保存结果。
    auto metadata_file = root / "client" / (id.get<std::string>() + ".torrent");
    assert(fs::is_regular_file(metadata_file));
    auto metadata_root = root / "metadata-only"; fs::create_directories(metadata_root);
    fs::copy_file(metadata_file, metadata_root / metadata_file.filename(), fs::copy_options::overwrite_existing);
    { std::ofstream file(metadata_root / "tasks.json"); file << json::array({{{"magnet", lt::make_magnet_uri(*info)}, {"downloading", false}, {"paused", false}}}).dump(); }
    auto metadata_engine = mb_torrent_open(metadata_root.c_str()); assert(metadata_engine);
    auto offline_metadata = request(metadata_engine, {{"action", "list"}});
    assert(offline_metadata.size() == 1 && offline_metadata[0]["files"].size() == 1);
    assert(offline_metadata[0]["downloaded"] == 0);
    mb_torrent_close(metadata_engine);
    request(engine, {{"action", "start"}, {"id", id}});
    for (int i = 0; i < 600; ++i) {
        std::this_thread::sleep_for(50ms); status = request(engine, {{"action", "status"}, {"id", id}});
        if (status["state"] == "complete") break;
    }
    if (status["state"] != "complete") { std::cerr << status.dump() << '\n'; return 4; }
    std::ifstream completed(status["files"][0]["path"].get<std::string>(), std::ios::binary);
    std::string downloaded((std::istreambuf_iterator<char>(completed)), {});
    assert(downloaded == payload);
    assert(request(engine, {{"action", "streamRange"}, {"id", id}, {"index", 0}, {"offset", 1}})["length"] == 16383);
    mb_torrent_close(engine);
    // 模拟旧版只留下完成分片、却没保存 info 字典的续传记录；恢复时必须使用元数据缓存。
    auto resume_file = root / "client" / (id.get<std::string>() + ".resume");
    std::ifstream resumed_input(resume_file, std::ios::binary);
    std::string resumed((std::istreambuf_iterator<char>(resumed_input)), {});
    auto restored = lt::read_resume_data(lt::span<char const>(resumed.data(), resumed.size()));
    assert(restored.ti && restored.ti->num_files() == 1);
    restored.ti.reset(); restored.peers.clear(); restored.trackers.clear(); restored.dht_nodes.clear();
    auto legacy_resume = lt::write_resume_data_buf(restored);
    { std::ofstream file(resume_file,std::ios::binary); file.write(legacy_resume.data(), legacy_resume.size()); }
    { std::ofstream file(root / "client/tasks.json"); file << json::array({{{"magnet", lt::make_magnet_uri(*info)}, {"downloading", true}, {"paused", false}}}).dump(); }
    seed.remove_torrent(handle); seed.pause();
    engine = mb_torrent_open((root / "client").c_str());
    assert(engine);
    auto list = request(engine, {{"action", "list"}});
    assert(list.size() == 1 && list[0]["files"].size() == 1);
    for (int i = 0; i < 100 && list[0]["state"] != "complete"; ++i) {
        std::this_thread::sleep_for(50ms); list = request(engine, {{"action", "list"}});
    }
    assert(list[0]["state"] == "complete" && list[0]["progress"] == 1.0);
    assert(list[0]["files"][0].contains("path"));
    request(engine, {{"action", "pause"}, {"id", id}});
    request(engine, {{"action", "remove"}, {"id", id}});
    assert(fs::is_regular_file(root / "client/downloads" / id.get<std::string>() / "fixture.bin"));
    mb_torrent_close(engine);
    std::cout << "PASS: metadata-only, local P2P download, byte verification, restart, pause and non-destructive removal\n";
}
