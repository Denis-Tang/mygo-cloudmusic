# Releasing

Windows 本地测试包用 `pwsh -NoProfile -File scripts/quality-gate.ps1 -BuildTest`，需要发布版的 GPU 补丁时加 `-Patched`。先检查首页 256/257/260 张封面、静止帧、Windows 原生窗口、图标与主题、播放恢复和公告，再运行 MyGo 静态检查及内部测试；必测项缺失、跳过或失败均不打包。产物在独立的 `build/test-版本-时间/`，不安装、不上传。

发布工作流在创建草稿前复用 Linux CI 和 Windows 原生门禁。保持草稿，先在真实账号上检查推荐页、侧栏切换、图标换色和恢复播放；确认候选包稳定并取得发布授权后才能手动发布。已发布版本不得复用标签覆盖。

1. Commit pending work, bring main up to date with origin, and run `go test ./internal/...`. Others push to main too, so a release cut from a stale main leaves out their work:

   ```bash
   git pull --rebase origin main
   ```

2. Bump `version` in `mygo.json`, and add a `## 0.1.8` section at the top of `CHANGELOG.md` saying, in Chinese, what changed for people using the app since the last release (`git log v0.1.7..HEAD`, after the pull). Commit both in a commit titled just the version, e.g. `0.1.8`. MyGo's updater shows that section in the app's update window, and the release page takes it as its notes; `mygo build` fails without one.
   公告第一段从 `internal/announcement/announcement.go` 选一句完整的友好开场，空一行后写更新内容。先说这次变化对听歌的人有什么帮助，别催促、责备或制造焦虑。需要新开场时，先审读再加入可选句。用 `go test ./internal/announcement -count=1` 检查；发布工作流会在创建草稿前核对实际提取的公告。门禁能验证开场和明确的禁用措辞，正文的语气仍需人工通读。

3. Push main first, and tag only once that push has gone through. Pushing both at once still pushes the tag when main is rejected, and the tag starts a release build of a commit that isn't on main:

   ```bash
   git push origin main
   git tag v0.1.8
   git push origin v0.1.8
   ```

   If main is rejected, pull again, add what came in to the changelog, amend the version commit, test, and push main again before tagging. If a tag went up on the wrong commit anyway, cancel its run, then delete the tag and the draft it made before tagging again:

   ```bash
   git push origin :refs/tags/v0.1.8
   gh release delete v0.1.8 --yes
   ```

4. `.github/workflows/release.yml` builds Windows and Linux and uploads them to a draft release. Wait for every job to pass:

   ```bash
   gh run watch "$(gh run list --workflow release.yml -L1 --json databaseId -q '.[0].databaseId')" --exit-status
   ```

   If a job fails, don't publish; fix it first.

5. Publish the draft and mark it latest:

   ```bash
   gh release edit v0.1.8 --draft=false --latest
   ```

6. Check the update feeds show the new version:

   ```bash
   curl -sL https://github.com/Denis-Tang/mygo-cloudmusic/releases/latest/download/update-windows-amd64.json
   curl -sL https://github.com/Denis-Tang/mygo-cloudmusic/releases/latest/download/update-linux-amd64.json
   ```

## The speech recognition libraries

Podcast captions run sherpa-onnx, whose libraries the app downloads with the model from the `sherpa-onnx-<version>` release, not from the app's own. They only change with sherpa-onnx's version, in `scripts/sherpa`. Then pack them again, signing the macOS ones with the app's Developer ID (the app's hardened runtime loads no others), commit the `internal/speech/natives.go` it writes, and upload them as a prerelease, which never becomes the latest that updates look for:

```bash
go run ./scripts/sherpa -sign "Developer ID Application: xinyu zeng (GJE9R5VE87)"
gh release create sherpa-onnx-2.0.1 --prerelease --latest=false build/sherpa/*
```
