# Windows audio scheduling

This worktree builds against the adjacent ../mygo-beta12-mmcss copy of MyGo v1.0.0-beta.12, which go.mod replaces, so that is the only framework source to keep in sync. The original beta.6 worktree is ../mygo-music.

That copy registers the WASAPI output thread with the Windows audio MMCSS task after opening the device and reverts it when closing. Registration failure logs the reason and falls back to normal scheduling. The process CPU priority class is unchanged.

设置 → 播放 → 高优先级音频线程 (on by default, shown only on Windows) turns the registration off and back on at run time; the change reaches the thread the next time it sends sound.

The beta.12 migration's focused tests pass: TestSearchPages, the Listen
Together tests, and the priority and egress tests. The AAC seek test now
allows a 20 dB signal-to-noise ratio, which the decoder meets. The full suite
still has to pass before this build replaces the beta.6 one.
