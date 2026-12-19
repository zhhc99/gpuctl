# gpuctl

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Platform: Windows | Linux](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-blue)](https://github.com/zhhc99/gpuctl)
[![Go Version](https://img.shields.io/github/go-mod/go-version/zhhc99/gpuctl)](https://github.com/zhhc99/gpuctl)
[![Latest Release](https://img.shields.io/github/v/release/zhhc99/gpuctl)](https://github.com/zhhc99/gpuctl/releases)

![gpuctl image](./docs/images/demo.png)

<!-- https://ray.so/#code=JCBncHVjdGwKSUQgICBOQU1FICAgICAgIFRFTVAgICBGQU4gICAgICAgICAgIFBPV0VSICAgVVRJTCAgICAgICAgICBDTE9DSyAgICAgICAgICAgIE1FTU9SWQowICAgIFJUWCA1MDYwICAgNTnCsEMgICA0MyUvMjExNXJwbSAgIDQ4VyAgICAgRzo0NSUgTTo2JSAgICBHOjI0NDUgTToxNTAwMSAgIDUuMy84LjBHQgoxICAgIFJUWCA0MDYwICAgNDjCsEMgICAzNyUvMTc5MnJwbSAgIDUyVyAgICAgRzo1NiUgTToyOCUgICBHOjE4MTUgTToyMTAgICAgIDAuNS8xNi4wR0IKCgokIGdwdWN0bCByZWxvYWQKRGV2aWNlIDAgKE5WSURJQSBHZUZvcmNlIFJUWCA1MDYwKToKICBb4pyUXSBQb3dlckxpbWl0ICgxMjNXKQogIFvinJRdIENsb2NrT2Zmc2V0R1BVICgyNDBNSHopCiAgW-KclF0gQ2xvY2tPZmZzZXRNZW0gKDIwMDBNSHopCiAgW-KclF0gQ2xvY2tMaW1pdEdQVSAoMjQ2ME1IeikKICBb4pyUXSBGYW5DdXJ2ZQo&language=shell&padding=16&background=false&darkMode=true&width=null&lineNumbers=false&theme=breeze -->

**GPU 状态管理和监控工具.**

## 功能

- [x] 查看功耗, 温度, 风扇, 频率, 内存状态
- [x] 调整功耗, 频率
- [x] 调整风扇 (支持风扇曲线)
- [x] 配置文件, 支持启动时自动应用

支持的 GPU:

- [x] NVIDIA (NVML)
- [ ] Intel (Level Zero)
- [ ] 不会有 AMD, 直到有跨平台的 API (to AMD: Intel 比你们起步晚, 但 API 仍然跨平台)

## 快速安装

通过仓库里的 `install` / `uninstall` 脚本安装 / 卸载.

提权说明: 脚本需要注册服务才能接管风扇.

### 安装

- **Linux:**

  ```bash
  curl -sSL https://raw.githubusercontent.com/zhhc99/gpuctl/main/install.sh | sudo bash
  ```

- **Windows**

  ```powershell
  powershell -ExecutionPolicy ByPass -Command "iwr -useb https://raw.githubusercontent.com/zhhc99/gpuctl/main/install.ps1 | iex"
  ```

### 卸载

- **Linux:**

  ```bash
  curl -sSL https://raw.githubusercontent.com/zhhc99/gpuctl/main/uninstall.sh | sudo bash
  ```

- **Windows**

  ```powershell
  powershell -ExecutionPolicy ByPass -Command "iwr -useb https://raw.githubusercontent.com/zhhc99/gpuctl/main/uninstall.ps1 | iex"
  ```

## 常用命令

**检视**所有 GPU 状态:

```bash
$ gpuctl
ID   NAME                      TEMP   FAN           POWER   UTIL         CLOCK            MEMORY
0    NVIDIA GeForce RTX 5060   59°C   42%/2100rpm   47W     G:49% M:6%   G:2445 M:15001   5.5/8.0GB
```

临时调整功耗墙为 130w 并**超频** +200MHz, 锁定频率不超过 2650MHz 以实现**降压**:

```
gpuctl tune pl=130 cogpu=200 clgpu=2650
```

> ⚠️ 一般**不认为**超频损伤硬件, 但**激进**参数可能导致**花屏**或**冻结**.

持久化配置文件, 每次开机都应用:

```bash
gpuctl edit
gpuctl reload
```

更多用法见 `gpuctl --help`.

## 已知问题

暂无.

## 编译源代码

在 `CGO_ENABLED=0` 下编译, 所得版本和 goreleaser 一致.

```bash
CGO_ENABLED=0 go build -o gpuctl ./cmd/gpuctl
```

如果希望带有版本号:

```bash
CGO_ENABLED=0 go build -o gpuctl -ldflags "-X 'github.com/zhhc99/gpuctl/internal/cli.Version=v1.0.0'" ./cmd/gpuctl
```

## 发布

提交代码后, 推送 tag 触发 goreleaser:

```bash
git tag vX.Y.Z
git push origin vX.Y.Z
```

GitHub Actions 会自动编译打包二进制然后发布. 可以手动填写该发布的 Release Notes.
