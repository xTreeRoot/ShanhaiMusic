// 通用 BT 引擎的 C 接口；参数和结果使用 UTF-8 JSON，调用方负责串行访问。
#pragma once
#ifdef __cplusplus
extern "C" {
#endif
void *mb_torrent_open(const char *directory);
void *mb_torrent_open_with_downloads(const char *directory, const char *downloads);
void *mb_torrent_open_with_network_gate(const char *directory, const char *downloads, int blocked);
char *mb_torrent_request(void *engine, const char *request);
void mb_torrent_free(char *value);
void mb_torrent_close(void *engine);
#ifdef __cplusplus
}
#endif
