# Windows audio scheduling

This worktree builds against the adjacent ../mygo-beta12-mmcss copy of MyGo v1.0.0-beta.12, which go.mod replaces, so that is the only framework source to keep in sync. The original beta.6 worktree is ../mygo-music.

That copy registers the WASAPI output thread with the Windows audio MMCSS task after opening the device and reverts it when closing. Registration failure logs the reason and falls back to normal scheduling. The app's CPU priority class is separate: 设置 → 播放 → 应用高优先级 asks Windows for the high class, and is off by default.

设置 → 播放 → 高优先级音频线程 (on by default, shown only on Windows) turns the registration off and back on at run time; the change reaches the thread the next time it sends sound.

The beta.12 migration's full suite passes: go test ./internal/... is green,
including the Listen Together, priority, egress, AMLL lyrics and stage tests.
The AAC seek test allows a 20 dB signal-to-noise ratio, which the decoder
meets.
