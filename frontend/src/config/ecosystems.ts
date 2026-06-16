import { Package, Feather, FileCode2, Hexagon, Diamond, Layers, Container, Box, Leaf } from "lucide-react";
import type { Ecosystem, ToolStatus } from "@/types";

/* =========================================================================
 * The ecosystem registry — the single source of truth for the UI.
 *
 * Adding a new repository type is one entry here (plus a backend engine when
 * it graduates to `status: "live"`). Field `key`s match the API body keys, so
 * the generic FlowCard renders download/upload forms with no per-ecosystem code.
 * ========================================================================= */
export const ECOSYSTEMS: Ecosystem[] = [
  {
    id: "npm",
    name: "npm",
    fullName: "Node.js Packages",
    format: "npm",
    accent: "#cb3837",
    icon: Package,
    status: "live",
    tools: ["npm"],
    scan: { endpoint: "/api/npm/scan", key: "content", file: "package-lock.json" },
    download: {
      endpoint: "/api/npm/download",
      title: "下载依赖（互联网）",
      desc: "拖入锁文件（package-lock.json / pnpm-lock.yaml / yarn.lock / bun.lock），用本机 npm pack 逐个拉取",
      badge: "DOWNLOAD",
      fields: [
        { type: "dropzone", storeKey: "packages", parse: "lockfile", label: "依赖锁文件", sub: "package-lock.json · pnpm-lock.yaml · yarn.lock · bun.lock" },
        { key: "outputDir", type: "dir", label: "输出目录（保存 .tgz）", autoOutput: true },
        {
          key: "registry",
          type: "combobox",
          label: "npm registry（互联网源）",
          default: "https://registry.npmjs.org",
          presets: [
            { label: "npm 官方", value: "https://registry.npmjs.org" },
            { label: "淘宝镜像 (npmmirror)", value: "https://registry.npmmirror.com" },
            { label: "腾讯云", value: "https://mirrors.cloud.tencent.com/npm/" },
            { label: "华为云", value: "https://mirrors.huaweicloud.com/repository/npm/" },
          ],
        },
        { key: "concurrency", type: "number", label: "并发", default: 6 },
      ],
    },
    upload: {
      endpoint: "/api/npm/upload",
      title: "上传到制品库（内网）",
      desc: "通过 npm publish 发布到 Artifact Keeper 的 npm 仓库（注册元数据，内网可直接 install）",
      badge: "UPLOAD",
      fields: [
        { key: "inputDir", type: "dir", label: "tarball 目录（含 .tgz）" },
        { key: "repo", type: "repo", label: "目标仓库" },
        { key: "concurrency", type: "number", label: "并发", default: 4 },
      ],
    },
  },
  {
    id: "maven",
    name: "Maven",
    fullName: "Java / JVM Artifacts",
    format: "maven",
    accent: "#e8804d",
    icon: Feather,
    status: "live",
    tools: ["mvn", "java"],
    scan: { endpoint: "/api/maven/scan", key: "dir", file: "pom.xml" },
    download: {
      endpoint: "/api/maven/download",
      title: "下载依赖（互联网）",
      desc: "运行本机 mvn dependency:go-offline，写入全新本地仓库目录",
      badge: "DOWNLOAD",
      fields: [
        { key: "pomDir", type: "dir", label: "项目目录（含 pom.xml）", scan: true },
        { key: "outputDir", type: "dir", label: "本地仓库输出目录（生成 GAV 结构）", hint: "建议使用空目录；上传时按此结构保留路径", autoOutput: true },
        {
          key: "mirror",
          type: "combobox",
          label: "Maven 镜像源（留空 = 使用 settings.xml）",
          default: "",
          placeholder: "https://maven.aliyun.com/repository/public",
          presets: [
            { label: "使用 settings.xml（默认）", value: "" },
            { label: "阿里云 public", value: "https://maven.aliyun.com/repository/public" },
            { label: "阿里云 central", value: "https://maven.aliyun.com/repository/central" },
            { label: "腾讯云", value: "https://mirrors.cloud.tencent.com/nexus/repository/maven-public/" },
            { label: "华为云", value: "https://mirrors.huaweicloud.com/repository/maven-public/" },
          ],
        },
      ],
    },
    upload: {
      endpoint: "/api/maven/upload",
      title: "上传到制品库（内网）",
      desc: "通过 REST API 推送，保留 groupId/artifactId/version 结构",
      badge: "UPLOAD",
      fields: [
        { key: "dir", type: "dir", label: "Maven 仓库目录" },
        { key: "repo", type: "repo", label: "目标仓库" },
        { key: "concurrency", type: "number", label: "并发", default: 4 },
      ],
    },
  },
  {
    id: "pypi",
    name: "PyPI",
    fullName: "Python Packages",
    format: "pypi",
    accent: "#4b8bbe",
    icon: FileCode2,
    status: "live",
    tools: ["uv", "pip"],
    requireAny: true,
    download: {
      endpoint: "/api/pip/download",
      title: "下载依赖（互联网）",
      desc: "拖入 requirements.txt / uv.lock / pyproject.toml，优先用 uv pip download 拉取 wheels / sdists",
      badge: "DOWNLOAD",
      fields: [
        { type: "dropzone", storeKey: "requirementsContent", parse: "pylock", label: "依赖清单", sub: "requirements.txt · uv.lock · pyproject.toml" },
        { key: "outputDir", type: "dir", label: "输出目录", autoOutput: true },
        { key: "indexUrl", type: "text", label: "额外 index URL（可选）", mono: true, placeholder: "https://pypi.org/simple" },
      ],
    },
    upload: {
      endpoint: "/api/pip/upload",
      title: "上传到制品库（内网）",
      desc: "通过 REST API 推送 wheel/sdist 到 PyPI 仓库",
      badge: "UPLOAD",
      fields: [
        { key: "dir", type: "dir", label: "包目录" },
        { key: "repo", type: "repo", label: "目标仓库" },
        { key: "concurrency", type: "number", label: "并发", default: 4 },
      ],
    },
  },
  {
    id: "go",
    name: "Go",
    fullName: "Go Modules",
    format: "go",
    accent: "#00add8",
    icon: Hexagon,
    status: "live",
    tools: ["go"],
    scan: { endpoint: "/api/go/scan", key: "dir", file: "go.mod" },
    download: {
      endpoint: "/api/go/download",
      title: "下载依赖（互联网）",
      desc: "在项目目录运行 go mod download，写入模块缓存（保留代理目录结构 .info/.mod/.zip）",
      badge: "DOWNLOAD",
      fields: [
        { key: "projectDir", type: "dir", label: "项目目录（含 go.mod / go.sum）", scan: true },
        { key: "outputDir", type: "dir", label: "模块缓存输出目录", hint: "代理文件将生成于其 cache/download 子目录；上传时指向同一目录即可", autoOutput: true },
        {
          key: "goproxy",
          type: "combobox",
          label: "GOPROXY（互联网源）",
          default: "https://goproxy.cn,direct",
          presets: [
            { label: "七牛 goproxy.cn", value: "https://goproxy.cn,direct" },
            { label: "阿里云", value: "https://mirrors.aliyun.com/goproxy/,direct" },
            { label: "goproxy.io", value: "https://goproxy.io,direct" },
            { label: "官方 proxy.golang.org", value: "https://proxy.golang.org,direct" },
          ],
        },
      ],
    },
    upload: {
      endpoint: "/api/go/upload",
      title: "上传到制品库（内网）",
      desc: "通过 REST API 推送 .info/.mod/.zip，保留 <module>/@v/<version> 代理结构",
      badge: "UPLOAD",
      fields: [
        { key: "dir", type: "dir", label: "模块缓存目录（下载输出目录）" },
        { key: "repo", type: "repo", label: "目标仓库" },
        { key: "concurrency", type: "number", label: "并发", default: 4 },
      ],
    },
  },
  { id: "nuget", name: "NuGet", fullName: ".NET / C# Packages", format: "nuget", accent: "#512bd4", icon: Diamond, status: "soon", tools: ["dotnet", "nuget"], plan: "dotnet restore / nuget restore 离线缓存 → REST API" },
  { id: "apt", name: "APT", fullName: "Debian / Ubuntu .deb", format: "apt", accent: "#d70a53", icon: Layers, status: "soon", tools: ["apt", "apt-get"], plan: "apt-get download 批量拉取 .deb → REST API" },
  { id: "docker", name: "Docker", fullName: "Container Images", format: "docker", accent: "#2496ed", icon: Container, status: "soon", tools: ["docker"], plan: "docker pull + save 导出镜像 → REST API" },
  { id: "cargo", name: "Cargo", fullName: "Rust Crates", format: "cargo", accent: "#dea584", icon: Box, status: "soon", tools: ["cargo"], plan: "cargo fetch 离线 vendor → REST API" },
  { id: "conda", name: "Conda", fullName: "Conda Packages", format: "conda", accent: "#43b02a", icon: Leaf, status: "soon", tools: ["conda"], plan: "conda download / environment.yml 离线导出 → REST API" },
];

export const LIVE_ECOSYSTEMS = ECOSYSTEMS.filter((e) => e.status === "live");
export const ecoById = (id: string) => ECOSYSTEMS.find((e) => e.id === id);

/** Whether an ecosystem has the tool(s) it needs. requireAny → any one (uv OR pip). */
export function isEcoReady(eco: Ecosystem, tools: ToolStatus[]): boolean {
  const found = (id: string) => !!tools.find((t) => t.id === id && t.found);
  return eco.requireAny ? eco.tools.some(found) : eco.tools.every(found);
}

/** Tool ids the ecosystem still needs (empty when ready). */
export function missingTools(eco: Ecosystem, tools: ToolStatus[]): string[] {
  const found = (id: string) => !!tools.find((t) => t.id === id && t.found);
  if (eco.requireAny) return eco.tools.some(found) ? [] : eco.tools.slice();
  return eco.tools.filter((id) => !found(id));
}
