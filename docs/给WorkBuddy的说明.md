# 给朋友的 WorkBuddy：怎么接手这个项目

这个包是为了「丢给另一台电脑上的 WorkBuddy，让它自己编译」准备的。朋友不需要懂 Go / Flutter，按下面做就行。

## 一、朋友要做的三步

1. 解压 `remote-launcher-完整分享包.zip`，得到一个 `remote-launcher/` 文件夹。
2. 在 WorkBuddy 里把这个文件夹作为**工作区**打开。
3. 把下面这段话发给 WorkBuddy：

> 这是「Remote Launcher 局域网远程启动」的完整源码包。请阅读 `README.md` 和 `docs/编译指南.md`，检查本机 Go / Flutter 环境，然后帮我编译出全部产物（Windows 托盘 exe、Linux 网关 amd64/arm64），把产物放到 `dist/` 并告诉我每个文件的路径。如果环境缺东西或编译报错，请自己排查修复；不要改动默认端口 17890，不要删除 `vendor/` 目录。

## 二、WorkBuddy 应该做什么（给它的执行要点）

1. **先看文档**：`README.md`（项目结构、配置、接口）、`docs/编译指南.md`（环境 + 命令）。
2. **查环境**：
   - `go version` → 需要 ≥ 1.22
   - `flutter --version` / `java -version` → 只有要编 APK 时才需要
3. **一键编译**：Windows 跑 `build\build_all.bat`，Linux/macOS/Git Bash 跑 `bash build/build_all.sh`。
   - 脚本已经写好 `-H windowsgui`、`-mod=vendor`、GOOS/GOARCH 交叉编译，产物落在 `dist/`。
   - 想要 APK 就在脚本后加 `apk` 参数，或按指南在 `android/` 里跑 `flutter pub get && flutter build apk --release`。
4. **验证**：`go build ./...` 能过；Windows 上跑一下 exe 确认托盘图标和设置面板正常。
5. **报告**：列出 `dist/` 下每个产物及用途，说明部署方式（见 `docs/网关部署.md`）。

## 三、几个容易踩的坑（提前告诉它）

| 坑 | 说明 |
|---|---|
| 编译 exe 弹黑框 | 必须带 `-ldflags "-H windowsgui -s -w"`，脚本里已经带了，别手工去掉 |
| exe 没图标 | `cmd/tray/rsrc_windows_amd64.syso` 必须留在 `cmd/tray/`，移到根目录就失效 |
| 依赖拉不下来 | `vendor/` 已随包，用 `-mod=vendor`，不需要联网、不需要 GOPROXY |
| `local.properties` 报错 | 本包故意不带这个文件（含原作者绝对路径），在 `android/` 里跑 `flutter pub get` 会自动生成 |
| Gradle 版本不兼容 | 原作者环境是 Gradle 9.5.0 / AGP 9.3.1 / Kotlin 2.4.20；朋友环境较旧就按报错调整 `android/android/settings.gradle.kts` 和 `gradle-wrapper.properties` |
| 多平台 runner 不见了 | `ios/ macos/ linux/ windows/` 都是 Flutter 生成的模板且含本机路径，已剔除；需要时 `flutter create .` 会补回 |
| `go vet` 的 unsafe.Pointer 提示 | Win32 消息结构体转换的正常提示，忽略即可 |

## 四、环境怎么装（WorkBuddy 可代为执行）

- **Go**：https://go.dev/dl/ 装 1.22+，或用包管理器（`winget install GoLang.Go` / `brew install go` / `apt install golang`）
- **Flutter**：https://docs.flutter.dev/get-started/install ，装完跑 `flutter doctor` 补齐缺项
- **JDK 17 + Android SDK**：装 Android Studio 最省事，或只装命令行工具 + `sdkmanager "platforms;android-35" "build-tools;35.0.0" "platform-tools"`
- **Python + Pillow**（可选）：`pip install pillow`，只在重新生成图标时用

## 五、编译完之后

- `dist/远程启动服务端.exe` → 拷到 Windows 电脑上双击，托盘右键「设置」添加要启动的程序
- `dist/istoreos/` → 传到 iStoreOS 路由器，按 `docs/网关部署.md` 部署，手机浏览器访问 `http://<路由器IP>:17890/`
- 也可以只编 APK 直连 PC，不用网关

## 六、不要做的事

- 不要把 17890 映射到公网（这套是家庭局域网方案，没有强鉴权）
- 不要删 `vendor/`、`assets/`、`internal/settingsui/fonts/`（内嵌字体）
- 不要改 PC 端接口路径 `/ping` `/state` `/cmd`，网关是按这三个写的
- 不要手工编辑 Flutter 的生成文件（`.dart_tool/`、`Generated.xcconfig` 等），让工具自己生成
