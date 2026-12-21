# Kế hoạch bổ sung action còn thiếu so với Git Extensions

## Phân tích context menu của Git Extensions `FileStatusList`

Git Extensions có 3 khu vực context menu:
1. **Commit tab** (FormCommit → Unstaged/Staged FileStatusList)
2. **Diff tab** (RevisionDiffControl → FileStatusList)
3. **File tree tab** (RevisionFileTreeControl)

---

## 1. Commit tab — Actions BỊ THIẾU

### 1.1 "Move/Rename" file/folder (M)
- **GE:** Chuột phải → Move (Alt+M) — hiện dialog nhập tên mới, dùng `git mv` cho tracked, `Rename` cho untracked
- **consen:** ❌ Chưa có
- **Implement:** Dialog nhập tên mới + backend `git mv` hoặc `os.Rename`

### 1.2 "Stop tracking this file" (`git rm --cached`)
- **GE:** Unstaged only, tracked files — `git rm --cached <file>`
- **consen:** ❌ Chưa có
- **Implement:** Backend `git rm --cached` + refresh status

### 1.3 "Open revision file as temp" / "Open as temp with..." (N / W)
- **GE:** Mở file ở revision hiện tại (first/parent revision) ra temp file, mở bằng default app
- **consen:** ❌ Chỉ có "Open working file" — không mở được revision blob
- **Implement:** Cần backend `git show <rev>:<path>` → temp file → open. Đã có `OpenRevisionFile` rồi! Chỉ cần bind vào menu.

### 1.4 "Save as..." (A)
- **GE:** Lưu nội dung revision blob vào vị trí tùy chọn
- **consen:** ❌ Chưa có trong commit tab (có trong file tree)
- **Implement:** Dùng `SaveRevisionFileAs` đã có

### 1.5 "Edit working directory file" (E) — mở trong editor tích hợp ✅ DONE
- **GE:** Mở file working directory trong text editor của app
- **consen:** ✅ Đã có — menu item "Edit the file" mở editPage trong context menu
- **Implement:** editpage.go — full text editor page with Ctrl+S save

### 1.6 Submodule submenu khi file là submodule ✅ DONE
- **GE:** Update submodule, Reset submodule changes, Stash submodule changes, Commit submodule changes
- **consen:** ✅ Đã có — submenu "Submodule" trong context menu khi file thuộc submodule (filetools.go)

### 1.7 "Copy AI prompt to clipboard" ✅ DONE
- **GE:** Copy diff của các file đã chọn + prompt prefix/suffix vào clipboard cho AI
- **consen:** ✅ Đã có (Ctrl+I)
- **Implement:** Lấy diff, thêm prompt template, copy vào clipboard

---

## 2. Diff tab / Revision diff — Actions BỊ THIẾU

### 2.1 "Cherry-pick changes" (Y) ✅ DONE
- **GE:** Cherry-pick changes of selected file(s) — `git checkout <rev> -- <path>` cho file
- **consen:** ✅ Đã có (Reset to revision trong file tree + Cherry-pick trong diff tab)
- **Implement:** Backend `git checkout <rev> -- <paths>` (CheckoutFileFromRevision)

### 2.2 Advanced difftool submenu ✅ DONE
- **GE:**
  - Diff A→B (first to selected) ✅
  - Diff B→A (reverse) ✅
  - Diff B→Local (selected to local) ✅
  - Diff A→Local (first to local) ✅
  - Diff two selected files (so sánh 2 file khác nhau) — optional, can add later
  - Diff with remembered file (nhớ 1 file rồi so sánh với file khác) — optional, can add later
  - Remember first/second rev for diff — optional, can add later
- **consen:** ✅ Có submenu Advanced difftool (reverse diff, diff to working directory, show in file tree)

### 2.3 "Show in file tree" / "Filter file in grid" ✅ DONE
- **GE:** Tới tab file tree, select/highlight file tương ứng
- **consen:** ✅ Đã có (T key shortcut in diff tab → switches to tree tab + filters)
- **Implement:** Chuyển tab, select file

### 2.4 "Open in Visual Studio" — SKIPPED (optional)
- **GE:** Mở file trong VS nếu cài đặt
- **consen:** ❌ Chưa có — bỏ qua, không cần thiết

---

## 3. File tree tab — Actions BỊ THIẾU

### 3.1 "Filter in grid" (G) ✅ DONE
- **GE:** Filter chỉ hiện file này trong grid
- **consen:** ✅ Đã có — context menu item trong file tree tab, set filter text

### 3.2 "Change in commit" — show diff between this file's parent and current
- **GE:** Click file trong file tree → hiện diff của file đó
- **consen:** ✅ Đã có

### 3.3 Context menu items còn thiếu trên file tree:
- ✅ Move/Rename — đã có trong commit tab file list context menu (filetools.go `workFileMenu()`)
- ✅ Stop tracking — đã có trong commit tab file list context menu (filetools.go `workFileMenu()`)
- Note: File tree tab shows revision files, so these working-dir operations are in commit tab, not File tree tab

---

## 4. Toolbar / View settings BỊ THIẾU

### 4.1 Sort and group by ✅ DONE
- **GE:**
  - Group by file path (tree/flat) ✅
  - Group by file extension (tree/flat) ✅
  - Group by file status (tree/flat) ✅
- **consen:** ✅ Đã có — treeTools buttons cho group by status và extension

### 4.2 "Dense tree" mode
- **GE:** Chain các thư mục chỉ có 1 subdir thành 1 dòng
- **consen:** ✅ Đã có (FileTreePanel flatten)

### 4.3 "Show diff for all parents" (merge commit)
- **GE:** Hiển thị diff của tất cả parent thay vì chỉ parent 1
- **consen:** ✅ Có (hiện merge diff)

### 4.4 "Show ignored files", "Show assume unchanged", "Show skip worktree"
- **GE:** Toolbar options trong context menu của file list
- **consen:** ✅ Có (FlaggedFilesDialog, file filter)

### 4.5 "Refresh on form focus" ✅ DONE
- **GE:** Tự refresh file list khi form nhận focus
- **consen:** ✅ Đã có (main.go:120-126 reloadStatus khi window nhận focus)

---

## 5. Backend APIs cần thêm

### 5.1 Move/Rename file
```go
func (a *App) MoveFile(oldPath, newPath string) error
```

### 5.2 Stop tracking
```go
func (a *App) StopTracking(paths []string) error
```

### 5.3 Cherry-pick file changes (checkout file from revision)
```go
func (a *App) CheckoutFileFromRevision(rev, path string) error
```

### 5.4 Get revision blob content
```go
func (a *App) GetRevisionBlob(rev, path string) ([]byte, error)
```

---

## 6. Thứ tự implement

### Phase 1 — Critical (Commit tab context menu)
1. ✅ Move/Rename file — dialog + backend
2. ✅ Stop tracking — menu item + backend
3. ✅ Open revision file as temp — bind API đã có
4. ✅ Save as — bind API đã có

### Phase 2 — Diff tab enhancements
5. ✅ Cherry-pick changes — menu + backend
6. ✅ Advanced difftool submenu

### Phase 3 — Nice to have
7. ✅ Show in file tree (cross-panel navigation)
8. ✅ Copy AI prompt
9. ✅ Submodule context menu items — đã có trong context menu file list

### Phase 4 — View settings
10. ✅ Sort and group by — group by status, group by extension
11. ✅ Refresh on form focus — tự động reloadStatus khi window nhận focus
