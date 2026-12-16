# 在会话和协作里查看交互图表

## 第一次试用

1. 在原生 Codex 终端的会话或协作输入框里输入 `$`，按名称或说明搜索技能。可以点击、用方向键选中后按回车或 Tab，也可按 Esc 收起。选择只会插入名称，你仍可继续编辑消息。
2. 如果终端列出了 `$visualize`，选中后描述要分析的数据和交互方式。没有该技能时，也可以直接要求生成独立的 HTML 文件。下面的请求可以直接试用。

   > 请用一组标为“演示”的 101 个采样点，做上下两张联动折线图。上图是并发写入数和等待数，下图是堆内存和缓存占用。底部放一个时间滑杆。拖动滑杆或指向曲线时，两个图上的游标、时间和数值同步更新。请把 CSS、JavaScript 和数据都写进一个 UTF-8 HTML 文件，保存在当前项目的 outputs 目录，文件小于 2 MiB。在最终回复里用 Markdown 链接给出文件的绝对路径。

3. 在助手回复、协作交付或办公室结果里点击「交互预览」。鼠标指向图表、触屏拖动或选中滑杆后按方向键。点「放大」可腾出更多空间。操作只影响当前预览。要保留文件，使用「下载」。
4. 协作开始前先选终端和项目。办公室输入 `@` 选择成员或全体，输入 `$` 查技能。跨终端协作时，技能取决于实际执行任务的电脑。

图表交互来自 HTML 本身。普通截图、Markdown 表格和静态 HTML 保持原样。旧消息缺少原文件时，需要重新生成文件。协作归档成功后，即使终端离线或源文件被移除，仍可读取归档副本。没有归档的会话附件需要终端在线且文件仍在原处。

## 预览限制

- 文件仍经原来的账号、终端、会话或归档权限校验。只在点击预览时加载。预览上限为 2 MiB，超过上限仍可按原附件规则下载。
- 图表放在独立的隔离框架内，不能读取父页面登录态、调用业务接口或提交表单。只允许内联代码与指定的可视化静态资源。优先生成自包含文件。依赖外部接口、其他本地文件或未允许的脚本时，预览可能不完整。不要在浏览器外直接执行不可信的下载文件。
- 原生 Codex 技能查询使用 [app-server 的 skills/list](https://learn.chatgpt.com/docs/app-server)，只向执行端发送已登记的项目目录。列表只展示已启用技能的名称和简短说明。选择技能不会安装、启用插件或发起会话。桌面应用专有的技能不一定出现在远程终端。
- 兼容 [Codex 的两种图表引用](https://github.com/openai/codex/blob/18c5281848150045f76598278dd3f6b07fda64a7/codex-rs/tui/src/inline_visualization.rs)。仅识别助手正文中独立成行的引用。代码示例按文本保留。旧版只给文件名时按原生会话的 UUIDv7 定位，不搜索其他会话。新版可读取当前会话的图表目录或当前项目的 `outputs` 输出。
- 核对的上游范围为 [9c874f1b41 到 18c5281848](https://github.com/openai/codex/compare/9c874f1b41...18c5281848)。这 157 次提交没有新增跟踪的 `SKILL.md`，仅修改了 `openai-docs` 示例。查看器复用了上游的样式、标签页和轮播控件，保留[许可和出处](../web/third_party/codex/NOTICE.txt)。隔离机制参考 [iframe sandbox](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/iframe)。

## Quick start

In a native Codex chat or collaboration, type `$` to find skills on the selected executor. Ask for a self-contained UTF-8 HTML chart under the current project's `outputs` directory and a Markdown link to its absolute path. Choose **Interactive preview** on the assistant attachment or delivery. Use the chart's controls, expand the viewer, or download the file. The viewer preserves interactions implemented by the file. It cannot add controls to a screenshot. Files up to 2 MiB can be previewed. Keep data and scripts in the file so it also works offline.
