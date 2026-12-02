// 桌面宿主通过标准输入输出调用相同的通用 BT 引擎。
#include "mb_torrent.h"
#include <iostream>
#include <string>
int main(int argc, char **argv) {
    if (argc != 2) return 2;
    auto engine = mb_torrent_open(argv[1]);
    if (!engine) { std::cerr << "无法初始化 BT 下载目录或会话\n"; return 1; }
    std::string line;
    while (std::getline(std::cin, line)) {
        auto result = mb_torrent_request(engine, line.c_str());
        std::cout << result << std::endl;
        mb_torrent_free(result);
    }
    mb_torrent_close(engine);
}
