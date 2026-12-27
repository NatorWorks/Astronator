// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

// Rechenhelfer fuer die Grafikkarte (Vulkan). Laeuft als eigener Prozess: stuerzt ein Grafiktreiber ab,
// rechnet Astronator auf dem Prozessor weiter. Verkehr ueber Ein- und Ausgabe, siehe gpu.go.
#define VK_NO_PROTOTYPES
#include "include/vulkan/vulkan_core.h"
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#include <windows.h>
static HANDLE hin, hout;
static int lesen(void *p, size_t n) {
  for (DWORD k; n; n -= k, p = (char *)p + k) if (!ReadFile(hin, p, n > 1 << 20 ? 1 << 20 : (DWORD)n, &k, NULL) || !k) return 0;
  return 1;
}
static int schreiben(const void *p, size_t n) {
  for (DWORD k; n; n -= k, p = (const char *)p + k) if (!WriteFile(hout, p, n > 1 << 20 ? 1 << 20 : (DWORD)n, &k, NULL) || !k) return 0;
  return 1;
}
static void kanal(void) { hin = GetStdHandle(STD_INPUT_HANDLE); hout = GetStdHandle(STD_OUTPUT_HANDLE); SetStdHandle(STD_OUTPUT_HANDLE, NULL); }
static void *lade(void) { HMODULE h = LoadLibraryExW(L"vulkan-1.dll", NULL, LOAD_LIBRARY_SEARCH_SYSTEM32); return h ? (void *)GetProcAddress(h, "vkGetInstanceProcAddr") : NULL; }
#else
#include <dlfcn.h>
#include <unistd.h>
static int aus_fd;
static int lesen(void *p, size_t n) {
  for (ssize_t k; n; n -= k, p = (char *)p + k) if ((k = read(0, p, n)) <= 0) return 0;
  return 1;
}
static int schreiben(const void *p, size_t n) {
  for (ssize_t k; n; n -= k, p = (const char *)p + k) if ((k = write(aus_fd, p, n)) <= 0) return 0;
  return 1;
}
static void kanal(void) { aus_fd = dup(1); dup2(2, 1); } // Treiber duerfen den Datenkanal nicht stoeren
static void *lade(void) { void *h = dlopen("libvulkan.so.1", RTLD_NOW); return h ? dlsym(h, "vkGetInstanceProcAddr") : NULL; }
#endif
static const uint32_t S_FALTEN[] = {
#include "falten.inc"
};
static const uint32_t S_FORMEN[] = {
#include "formen.inc"
};

#define FN(X) X(vkEnumeratePhysicalDevices) X(vkGetPhysicalDeviceProperties) X(vkGetPhysicalDeviceQueueFamilyProperties) X(vkGetPhysicalDeviceMemoryProperties) X(vkCreateDevice) X(vkGetDeviceQueue) X(vkCreateBuffer) X(vkGetBufferMemoryRequirements) X(vkAllocateMemory) X(vkFreeMemory) X(vkDestroyBuffer) X(vkBindBufferMemory) X(vkMapMemory) X(vkCreateDescriptorSetLayout) X(vkCreatePipelineLayout) X(vkCreateShaderModule) X(vkCreateComputePipelines) X(vkCreateDescriptorPool) X(vkAllocateDescriptorSets) X(vkUpdateDescriptorSets) X(vkCreateCommandPool) X(vkAllocateCommandBuffers) X(vkBeginCommandBuffer) X(vkEndCommandBuffer) X(vkCmdBindPipeline) X(vkCmdBindDescriptorSets) X(vkCmdPushConstants) X(vkCmdDispatch) X(vkCmdPipelineBarrier) X(vkCmdCopyBuffer) X(vkCreateFence) X(vkResetFences) X(vkWaitForFences) X(vkQueueSubmit) X(vkInvalidateMappedMemoryRanges)
#define X(f) static PFN_##f f;
FN(X)
#undef X

#define NL 24
#define NNETZ 8
enum { EIN, E1A, E1B, D1, E2A, E2B, D2, E3A, E3B, D3, M1A, M1B, M2A, M2B, U3, F3A, F3B, U2, F2A, F2B, U1, F1A, F1B, AUS };
static const short FORM[NL][3] = {{12, 32, 3}, {32, 32, 3}, {32, 32, 3}, {128, 64, 1}, {64, 64, 3}, {64, 64, 3}, {256, 96, 1}, {96, 96, 3}, {96, 96, 3}, {384, 128, 1}, {128, 128, 3}, {128, 128, 3}, {128, 128, 3}, {128, 128, 3}, {128, 384, 1}, {96, 96, 3}, {96, 96, 3}, {96, 256, 1}, {64, 64, 3}, {64, 64, 3}, {64, 128, 1}, {32, 32, 3}, {32, 32, 3}, {32, 12, 3}};
enum { TMAX = 384, NBEF = 6 };
#define DVEC ((VkDeviceSize)(TMAX / 2) * (TMAX / 2) * 60)

typedef struct { VkBuffer b; VkDeviceMemory m; void *p; } Puffer;
typedef struct { int W, H, ci, co, gew, bia, ein, aus, art; } Druck;
static VkPhysicalDevice pd;
static VkDevice dv;
static VkQueue qu;
static VkPhysicalDeviceMemoryProperties mp;
static VkPipeline pf3, pf1, pform;
static VkPipelineLayout pl;
static VkDescriptorPool dp;
static VkDescriptorSetLayout dl;
static VkCommandBuffer cb[NBEF];
static VkFence fe;
static Puffer dat, ueb; // Rechenspeicher auf der Karte, Uebergabespeicher
static struct { VkDescriptorSet ds; int gw[NL], bi[NL], da; } netz[NNETZ];

static int puffer(Puffer *o, VkDeviceSize n, int host) {
  VkBufferCreateInfo ci = {.sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO, .size = n, .usage = VK_BUFFER_USAGE_STORAGE_BUFFER_BIT | VK_BUFFER_USAGE_TRANSFER_SRC_BIT | VK_BUFFER_USAGE_TRANSFER_DST_BIT};
  if (vkCreateBuffer(dv, &ci, 0, &o->b)) return 0;
  VkMemoryRequirements r;
  vkGetBufferMemoryRequirements(dv, o->b, &r);
  const VkMemoryPropertyFlags W[2][3] = {{VK_MEMORY_PROPERTY_DEVICE_LOCAL_BIT, 0, 0}, {VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT | VK_MEMORY_PROPERTY_HOST_COHERENT_BIT | VK_MEMORY_PROPERTY_HOST_CACHED_BIT, VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT | VK_MEMORY_PROPERTY_HOST_COHERENT_BIT, VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT | VK_MEMORY_PROPERTY_HOST_COHERENT_BIT}};
  for (int w = 0; w < 3; w++)
    for (uint32_t i = 0; i < mp.memoryTypeCount; i++)
      if ((r.memoryTypeBits >> i & 1) && (mp.memoryTypes[i].propertyFlags & W[host][w]) == W[host][w]) {
        VkMemoryAllocateInfo ai = {.sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, .allocationSize = r.size, .memoryTypeIndex = i};
        if (vkAllocateMemory(dv, &ai, 0, &o->m)) continue;
        if (vkBindBufferMemory(dv, o->b, o->m, 0)) return 0;
        return !host || !vkMapMemory(dv, o->m, 0, VK_WHOLE_SIZE, 0, &o->p);
      }
  return 0;
}
static VkPipeline bahn(const uint32_t *s, size_t n, int k) {
  VkShaderModuleCreateInfo mi = {.sType = VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, .codeSize = n, .pCode = s};
  VkShaderModule m;
  if (vkCreateShaderModule(dv, &mi, 0, &m)) return 0;
  VkSpecializationMapEntry e = {0, 0, 4};
  VkSpecializationInfo si = {1, &e, 4, &k};
  VkComputePipelineCreateInfo pi = {.sType = VK_STRUCTURE_TYPE_COMPUTE_PIPELINE_CREATE_INFO, .stage = {.sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO, .stage = VK_SHADER_STAGE_COMPUTE_BIT, .module = m, .pName = "main", .pSpecializationInfo = k ? &si : 0}, .layout = pl};
  VkPipeline p;
  return vkCreateComputePipelines(dv, 0, 1, &pi, 0, &p) ? 0 : p;
}
static const char *start(int auchcpu, char *name) {
  PFN_vkGetInstanceProcAddr gi = (PFN_vkGetInstanceProcAddr)lade();
  if (!gi) return "kein Vulkan-Treiber installiert";
  PFN_vkCreateInstance mk = (PFN_vkCreateInstance)gi(0, "vkCreateInstance");
  VkApplicationInfo ap = {.sType = VK_STRUCTURE_TYPE_APPLICATION_INFO, .pApplicationName = "Astronator", .apiVersion = VK_API_VERSION_1_0};
  VkInstanceCreateInfo ii = {.sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO, .pApplicationInfo = &ap};
  VkInstance in;
  if (!mk || mk(&ii, 0, &in)) return "kein Vulkan-Treiber installiert";
#define X(f) if (!(f = (PFN_##f)gi(in, #f))) return "Vulkan-Treiber unvollständig";
  FN(X)
#undef X
  VkPhysicalDevice d[16];
  uint32_t n = 16, best = 0, bq = 0;
  VkResult er = vkEnumeratePhysicalDevices(in, &n, d);
  if (er != VK_SUCCESS && er != VK_INCOMPLETE) n = 0;
  for (uint32_t i = 0; i < n; i++) {
    VkPhysicalDeviceProperties p;
    vkGetPhysicalDeviceProperties(d[i], &p);
    uint32_t w = p.deviceType == VK_PHYSICAL_DEVICE_TYPE_DISCRETE_GPU ? 4 : p.deviceType == VK_PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU ? 3 : p.deviceType == VK_PHYSICAL_DEVICE_TYPE_CPU ? (auchcpu ? 1 : 0) : 2;
    if (w <= best || p.limits.maxStorageBufferRange < DVEC * 16) continue;
    VkQueueFamilyProperties q[32];
    uint32_t nq = 32;
    vkGetPhysicalDeviceQueueFamilyProperties(d[i], &nq, q);
    int f = -1;
    for (uint32_t j = 0; j < nq; j++) // eigene Rechenwarteschlange stoert die Bildschirmausgabe am wenigsten
      if ((q[j].queueFlags & VK_QUEUE_COMPUTE_BIT) && (f < 0 || !(q[j].queueFlags & VK_QUEUE_GRAPHICS_BIT))) f = (int)j;
    if (f < 0) continue;
    best = w, bq = (uint32_t)f, pd = d[i];
    snprintf(name, 200, "%s", p.deviceName);
  }
  if (!best) return "keine geeignete Grafikkarte gefunden";
  float pr = .5f;
  VkDeviceQueueCreateInfo qi = {.sType = VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO, .queueFamilyIndex = bq, .queueCount = 1, .pQueuePriorities = &pr};
  VkDeviceCreateInfo di = {.sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO, .queueCreateInfoCount = 1, .pQueueCreateInfos = &qi};
  if (vkCreateDevice(pd, &di, 0, &dv)) return "Grafikkarte lässt sich nicht öffnen";
  vkGetDeviceQueue(dv, bq, 0, &qu);
  vkGetPhysicalDeviceMemoryProperties(pd, &mp);
  VkDescriptorSetLayoutBinding b[3];
  for (uint32_t i = 0; i < 3; i++) b[i] = (VkDescriptorSetLayoutBinding){i, VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, 1, VK_SHADER_STAGE_COMPUTE_BIT, 0};
  VkDescriptorSetLayoutCreateInfo li = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO, .bindingCount = 3, .pBindings = b};
  VkPushConstantRange pc = {VK_SHADER_STAGE_COMPUTE_BIT, 0, sizeof(Druck)};
  if (vkCreateDescriptorSetLayout(dv, &li, 0, &dl)) return "Grafikspeicher";
  VkPipelineLayoutCreateInfo pi = {.sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO, .setLayoutCount = 1, .pSetLayouts = &dl, .pushConstantRangeCount = 1, .pPushConstantRanges = &pc};
  if (vkCreatePipelineLayout(dv, &pi, 0, &pl)) return "Grafikspeicher";
  pf3 = bahn(S_FALTEN, sizeof S_FALTEN, 3), pf1 = bahn(S_FALTEN, sizeof S_FALTEN, 1), pform = bahn(S_FORMEN, sizeof S_FORMEN, 0);
  if (!pf3 || !pf1 || !pform) return "Rechenprogramm wird vom Treiber abgelehnt";
  VkDescriptorPoolSize ps = {VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, 3 * NNETZ};
  VkDescriptorPoolCreateInfo pp = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, .maxSets = NNETZ, .poolSizeCount = 1, .pPoolSizes = &ps};
  VkCommandPoolCreateInfo cp = {.sType = VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO, .flags = VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER_BIT, .queueFamilyIndex = bq};
  VkCommandPool pool;
  if (vkCreateDescriptorPool(dv, &pp, 0, &dp) || vkCreateCommandPool(dv, &cp, 0, &pool)) return "Grafikspeicher";
  VkCommandBufferAllocateInfo ca = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO, .commandPool = pool, .commandBufferCount = NBEF};
  VkFenceCreateInfo fi = {.sType = VK_STRUCTURE_TYPE_FENCE_CREATE_INFO};
  if (vkAllocateCommandBuffers(dv, &ca, cb) || vkCreateFence(dv, &fi, 0, &fe)) return "Grafikspeicher";
  if (!puffer(&dat, DVEC * 16, 0) || !puffer(&ueb, (VkDeviceSize)TMAX * TMAX * 3 * 4, 1)) return "zu wenig Grafikspeicher";
  return 0;
}
static float halb(uint16_t h) {
  uint32_t s = (uint32_t)(h & 0x8000) << 16, e = (h >> 10) & 31, m = h & 1023;
  union { uint32_t u; float f; } v;
  if (!e) { v.f = (float)m / 16777216.f; v.u |= s; return v.f; }
  v.u = s | ((e + 112) << 23) | (m << 13);
  return v.f;
}
static int abgabe(int k) {
  VkSubmitInfo s[NBEF];
  for (int i = 0; i < k; i++) s[i] = (VkSubmitInfo){.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO, .commandBufferCount = 1, .pCommandBuffers = &cb[i]};
  vkResetFences(dv, 1, &fe);
  return !vkQueueSubmit(qu, (uint32_t)k, s, fe) && !vkWaitForFences(dv, 1, &fe, VK_TRUE, 25000000000ull);
}
static int beginn(int i) {
  VkCommandBufferBeginInfo bi = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT};
  return !vkBeginCommandBuffer(cb[i], &bi);
}
static int netzladen(uint32_t id, const uint16_t *q, size_t n) {
  size_t need = 0, gw = 0, bi = 0;
  for (int i = 0; i < NL; i++) need += (size_t)FORM[i][1] * (FORM[i][0] * FORM[i][2] * FORM[i][2] + 1);
  if (id >= NNETZ || n != need * 2 || netz[id].da) return 0;
  for (int i = 0; i < NL; i++) netz[id].gw[i] = (int)(gw / 16), netz[id].bi[i] = (int)(bi / 4), gw += (size_t)FORM[i][0] * FORM[i][1] * FORM[i][2] * FORM[i][2], bi += (size_t)FORM[i][1];
  Puffer G, B, u;
  if (!puffer(&G, gw * 4, 0) || !puffer(&B, bi * 4, 0) || !puffer(&u, (gw + bi) * 4, 1)) return 0;
  float *g = u.p, *b = g + gw;
  for (int i = 0; i < NL; i++) {
    int ci = FORM[i][0], co = FORM[i][1], K = FORM[i][2];
    for (int o = 0; o < co; o++) for (int c = 0; c < ci; c++) for (int t = 0; t < K * K; t++) g[(((size_t)(o / 4) * K * K + t) * (ci / 4) + c / 4) * 16 + c % 4 * 4 + o % 4] = halb(*q++);
    for (int o = 0; o < co; o++) b[o] = halb(*q++);
    g += (size_t)ci * co * K * K, b += co;
  }
  VkBufferCopy c1 = {0, 0, gw * 4}, c2 = {gw * 4, 0, bi * 4};
  if (!beginn(0)) return 0;
  vkCmdCopyBuffer(cb[0], u.b, G.b, 1, &c1);
  vkCmdCopyBuffer(cb[0], u.b, B.b, 1, &c2);
  if (vkEndCommandBuffer(cb[0]) || !abgabe(1)) return 0;
  vkDestroyBuffer(dv, u.b, 0);
  vkFreeMemory(dv, u.m, 0);
  VkDescriptorSetAllocateInfo ai = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, .descriptorPool = dp, .descriptorSetCount = 1, .pSetLayouts = &dl};
  if (vkAllocateDescriptorSets(dv, &ai, &netz[id].ds)) return 0;
  VkDescriptorBufferInfo in[3] = {{dat.b, 0, VK_WHOLE_SIZE}, {G.b, 0, VK_WHOLE_SIZE}, {B.b, 0, VK_WHOLE_SIZE}};
  VkWriteDescriptorSet w[3];
  for (uint32_t i = 0; i < 3; i++) w[i] = (VkWriteDescriptorSet){.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET, .dstSet = netz[id].ds, .dstBinding = i, .descriptorCount = 1, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .pBufferInfo = &in[i]};
  vkUpdateDescriptorSets(dv, 3, w, 0, 0);
  return netz[id].da = 1;
}
static VkCommandBuffer cc;
static int nid;
static void warte(void) {
  VkMemoryBarrier b = {.sType = VK_STRUCTURE_TYPE_MEMORY_BARRIER, .srcAccessMask = VK_ACCESS_SHADER_WRITE_BIT | VK_ACCESS_TRANSFER_WRITE_BIT, .dstAccessMask = VK_ACCESS_SHADER_READ_BIT | VK_ACCESS_SHADER_WRITE_BIT | VK_ACCESS_TRANSFER_READ_BIT};
  VkPipelineStageFlags s = VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT | VK_PIPELINE_STAGE_TRANSFER_BIT;
  vkCmdPipelineBarrier(cc, s, s, 0, 1, &b, 0, 0, 0, 0);
}
static void los(VkPipeline p, Druck d) {
  warte();
  vkCmdBindPipeline(cc, VK_PIPELINE_BIND_POINT_COMPUTE, p);
  vkCmdPushConstants(cc, pl, VK_SHADER_STAGE_COMPUTE_BIT, 0, sizeof d, &d);
  vkCmdDispatch(cc, (uint32_t)(d.W + 7) / 8, (uint32_t)(d.H + 7) / 8, (uint32_t)d.co);
}
static void falten(int i, int ein, int aus, int H, int W, int art) {
  los(FORM[i][2] == 3 ? pf3 : pf1, (Druck){W, H, FORM[i][0] / 4, FORM[i][1] / 4, netz[nid].gw[i], netz[nid].bi[i], ein, aus, art});
}
static void rest(int i, int x, int t, int H, int W) {
  falten(i, x, t, H, W, 1);
  falten(i + 1, t, x, H, W, 2);
}
static int naechster(int *k) {
  if (vkEndCommandBuffer(cb[*k]) || !beginn(++*k)) return 0;
  cc = cb[*k];
  vkCmdBindDescriptorSets(cc, VK_PIPELINE_BIND_POINT_COMPUTE, pl, 0, 1, &netz[nid].ds, 0, 0);
  return 1;
}
static int rechnen(int id, const float *ein, float *aus, int H, int W) {
  int h = H / 2, w = W / 2, n = h * w, k = 0;
  if (id < 0 || id >= NNETZ || !netz[id].da || H < 16 || W < 16 || H % 16 || W % 16 || H > TMAX || W > TMAX) return 0;
  float *u = ueb.p;
  for (int c = 0; c < 3; c++) for (int y = 0; y < H; y++) for (int x = 0; x < W; x++) u[((y / 2 * w + x / 2) * 3 + c) * 4 + y % 2 * 2 + x % 2] = ein[((size_t)c * H + y) * W + x];
  // Belegung in Vierergruppen: Stufen 1 bis 4, danach zwei Arbeitsbereiche
  int x1 = 0, x2 = x1 + n * 8, x3 = x2 + n * 4, x4 = x3 + n * 2, t1 = x4 + n, t2 = t1 + n * 8;
  nid = id;
  if (!beginn(0)) return 0;
  cc = cb[0];
  vkCmdBindDescriptorSets(cc, VK_PIPELINE_BIND_POINT_COMPUTE, pl, 0, 1, &netz[id].ds, 0, 0);
  VkBufferCopy c1 = {0, (VkDeviceSize)t1 * 16, (VkDeviceSize)n * 48};
  vkCmdCopyBuffer(cc, ueb.b, dat.b, 1, &c1);
  falten(EIN, t1, x1, h, w, 0);
  rest(E1A, x1, t1, h, w);
  los(pform, (Druck){w / 2, h / 2, 8, 32, 0, 0, x1, t1, 0});
  falten(D1, t1, x2, h / 2, w / 2, 0);
  if (!naechster(&k)) return 0; // kleine Haeppchen, damit der Treiber nicht wegen Zeitueberschreitung abbricht
  rest(E2A, x2, t1, h / 2, w / 2);
  los(pform, (Druck){w / 4, h / 4, 16, 64, 0, 0, x2, t1, 0});
  falten(D2, t1, x3, h / 4, w / 4, 0);
  rest(E3A, x3, t1, h / 4, w / 4);
  los(pform, (Druck){w / 8, h / 8, 24, 96, 0, 0, x3, t1, 0});
  falten(D3, t1, x4, h / 8, w / 8, 0);
  rest(M1A, x4, t1, h / 8, w / 8);
  rest(M2A, x4, t1, h / 8, w / 8);
  if (!naechster(&k)) return 0;
  falten(U3, x4, t1, h / 8, w / 8, 0);
  los(pform, (Druck){w / 4, h / 4, 96, 24, 0, 0, t1, x3, 4});
  rest(F3A, x3, t1, h / 4, w / 4);
  falten(U2, x3, t1, h / 4, w / 4, 0);
  los(pform, (Druck){w / 2, h / 2, 64, 16, 0, 0, t1, x2, 4});
  rest(F2A, x2, t1, h / 2, w / 2);
  if (!naechster(&k)) return 0;
  falten(U1, x2, t1, h / 2, w / 2, 0);
  los(pform, (Druck){w, h, 32, 8, 0, 0, t1, x1, 4});
  rest(F1A, x1, t1, h, w);
  falten(AUS, x1, t2, h, w, 0);
  warte();
  VkBufferCopy c2 = {(VkDeviceSize)t2 * 16, 0, (VkDeviceSize)n * 48};
  vkCmdCopyBuffer(cc, dat.b, ueb.b, 1, &c2);
  VkMemoryBarrier hb = {.sType = VK_STRUCTURE_TYPE_MEMORY_BARRIER, .srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT, .dstAccessMask = VK_ACCESS_HOST_READ_BIT};
  vkCmdPipelineBarrier(cc, VK_PIPELINE_STAGE_TRANSFER_BIT, VK_PIPELINE_STAGE_HOST_BIT, 0, 1, &hb, 0, 0, 0, 0);
  if (vkEndCommandBuffer(cc) || !abgabe(k + 1)) return 0;
  for (int c = 0; c < 3; c++) for (int y = 0; y < H; y++) for (int x = 0; x < W; x++) {
    size_t i = ((size_t)c * H + y) * W + x;
    aus[i] = ein[i] + u[((y / 2 * w + x / 2) * 3 + c) * 4 + y % 2 * 2 + x % 2];
  }
  return 1;
}

int gpu_helfer(int auchcpu) {
  kanal();
  char name[200] = "", zeile[300];
  const char *f = start(auchcpu, name);
  int n = snprintf(zeile, sizeof zeile, "%s %s\n", f ? "NEIN" : "OK", f ? f : name);
  if (!schreiben(zeile, (size_t)n) || f) return 1;
  float *e = malloc((size_t)TMAX * TMAX * 12), *a = malloc((size_t)TMAX * TMAX * 12);
  uint32_t k[4];
  if (!e || !a) return 1;
  while (lesen(k, sizeof k)) { // Befehl, Netz, Groesse/Hoehe, Breite
    uint32_t ok = 0;
    if (k[0] == 1 && k[2] < 1u << 26) {
      void *d = malloc(k[2]);
      if (!d || !lesen(d, k[2])) return 1;
      ok = (uint32_t)netzladen(k[1], d, k[2]);
      free(d);
      if (!schreiben(&ok, 4)) return 1;
    } else if (k[0] == 2 && k[2] <= TMAX && k[3] <= TMAX) {
      size_t m = (size_t)k[2] * k[3] * 12;
      if (!lesen(e, m)) return 1;
      ok = (uint32_t)rechnen((int)k[1], e, a, (int)k[2], (int)k[3]);
      if (!schreiben(&ok, 4) || (ok && !schreiben(a, m))) return 1;
    } else return 1;
  }
  return 0;
}
#ifndef _WIN32
int main(int argc, char **argv) { return gpu_helfer(argc > 1 && !strcmp(argv[1], "auch-cpu")); }
#endif
