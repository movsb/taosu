#ifndef TAOSU_CORE_H
#define TAOSU_CORE_H
#include <stdint.h>
uint64_t TaosuCreate(const char *directory);
typedef void (*TaosuSyncCallback)(const char *revision, int success);
char *TaosuSync(const char *data, TaosuSyncCallback callback);
void TaosuDestroy(uint64_t handle);
char *TaosuRequest(uint64_t handle, const char *action, int key, const char *text);
void TaosuFree(char *value);
#endif
