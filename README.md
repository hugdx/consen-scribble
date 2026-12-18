<img src="build/appicon.png" width="96" align="right" alt="">

# Consen - Scribble

Bản sao đa nền tảng (Windows / macOS / Linux) của giao diện **Git Extensions**, viết bằng **Wails v3.1.0** (Go + React/TypeScript). Ứng dụng gọi trực tiếp `git` CLI của hệ thống nên hành vi giống hệt dòng lệnh (SSH, credential helper, hooks, LFS).

*English summary: Consen - Scribble is a cross-platform Git GUI inspired by Git Extensions. Go backend that shells out to the system `git`, React frontend, packaged with Wails v3 for Windows, macOS and Linux.*

## Tính năng (MVP)

- Lịch sử: đồ thị commit; tìm nhanh khi gõ (Alt+↑/↓); lọc nhanh theo message / author / committer / nội dung diff, regex, tham số git log bắt đầu bằng --; lọc nâng cao (ngày, path, branch, merge, first parent, simplify, giới hạn số commit)
- Menu View: hiện/ẩn remote branch, tag, stash, reflog (commit unreachable màu xám), git notes; sắp xếp theo ngày / author date / topo; tô commit của mình, làm mờ commit không liên quan
- So sánh: Ctrl+click 2 commit, so với working directory, từ merge base, range-diff
- Diff: bỏ qua whitespace, số dòng context, cả file, treat as text, thuật toán diff, chọn parent / combined diff cho merge, side-by-side, tô từ thay đổi, hiện ký tự ẩn, thước dọc, tìm (Ctrl+F), tới dòng (Ctrl+G), diff ảnh, mở difftool ngoài
- Chi tiết commit: tab GPG, git notes (xem/sửa), branch/tag chứa commit, tag gần nhất; File tree tìm theo nội dung (git grep); blame bỏ qua whitespace, dò dòng di chuyển/sao chép, blame bản trước; file history theo dõi đổi tên
- Repository: tạo repo thường hoặc bare (central), clone bare
- Commit: stage/unstage/reset theo file, hunk hoặc từng dòng; amend, sign-off, reset author, author/ngày tùy chọn, bỏ qua hook (--no-verify), ký GPG; Commit & Push; undo commit cuối
- Hộp message: lịch sử message gần đây (Ctrl+↑/↓), commit.template, vạch giới hạn độ dài dòng, cảnh báo dòng 2 không trống, tự xuống dòng
- Danh sách file: lọc theo tên, hiện/ẩn untracked và ignored; assume-unchanged / skip-worktree; clean working directory có xem trước
- Stash: có untracked, chỉ staged, keep index, chỉ file đã chọn, apply/pop có --index, đổi tên, tạo branch từ stash, xóa hết
- Branch: tạo/xóa/đổi tên/checkout, merge (có chiến lược và tùy chọn `-X`)
- Branch (nâng cao): checkout khi có thay đổi local (giữ / merge / stash / reset), branch orphan, xóa nhiều branch, đặt / bỏ upstream, đánh dấu upstream đã bị xóa, kiểm chữ ký tag; ahead / behind trên toolbar và sidebar
- Rebase: onto branch/tag/commit, khoảng commit cụ thể (from/onto), autosquash, autostash, ignore date, committer date = author date, update refs (cần git 2.38+)
- Interactive rebase: bảng todo kéo thả (hoặc Alt+↑/↓), pick / reword / edit / squash / fixup (fixup -C cần git 2.32+) / drop / exec / break, phím tắt p r e s f d; message reword/squash nhập trong app (không mở editor terminal), nút "Stop rebase here" để dừng; drop commit có hộp xác nhận
- Sửa lịch sử từ menu chuột phải commit (Advanced): interactive rebase từ commit đó, reword, edit, tạo commit fixup! / squash! / amend! (amend! cần git 2.32+), amend commit cũ bằng thay đổi đã stage (tạo commit fixup! rồi rebase với todo riêng, chỉ gộp đúng commit đó); reword/edit/amend không dùng được trên merge commit
- Cherry-pick / revert nhiều commit (Shift+click chọn khoảng rồi chuột phải; cherry-pick áp dụng từ commit cũ nhất, revert từ mới nhất), `-x`, `-n`, chọn parent (mainline) cho merge commit (chọn lẫn merge và commit thường thì chỉ parent 1)
- Reset: soft / mixed / hard / merge / keep (hard và merge có hộp xác nhận)
- Banner thao tác đang dở (rebase, cherry-pick, revert, merge, git am): tiến độ rebase / số patch, lý do dừng (conflict, edit, exec lỗi, break, patch không áp được), số commit còn lại; Continue / Skip / Abort; với git am có nút "View patch" xem patch đang dừng
- Tag: lightweight / annotated / ký GPG, push tag lên remote, xóa tag (cả trên remote)
- Patch: tạo patch từ một commit (chuột phải) hoặc một khoảng commit (Shift+click; khoảng gồm cả commit cũ nhất và mới nhất đã chọn, merge commit không tạo patch), ra thư mục (mỗi commit một file) hoặc một file, cover letter, sign-off; file đã có trong thư mục thì hỏi xác nhận ghi đè, hủy giữa chừng thì các file đã ghi được giữ lại
- Áp patch: git am (mỗi patch một commit; là một thao tác riêng, dừng khi patch không áp được và hiện trên banner với Continue / Skip / Abort) hoặc git apply (chỉ working directory); chọn nhiều file hoặc cả thư mục (lấy các file .patch / .diff / .eml / .mbox trực tiếp trong thư mục, xếp theo tên, bỏ qua cover letter), sign-off (chỉ git am), 3-way, bỏ qua whitespace. Patch lưu với CRLF: git am áp được, git apply cần bật "Ignore whitespace" (app gợi ý dùng git am khi gặp lỗi này). Fetch nền tạm dừng khi git am đang dừng
- Xem file patch (mbox hoặc diff thường, kể cả mail quoted-printable / base64, tối đa 16 MiB) trong diff viewer
- Archive: zip / tar / tar.gz cho cả revision hoặc một path, có prefix (thư mục gốc trong file nén)
- Bisect: bắt đầu với commit bad / good (tùy chọn chỉ theo first parent, term tự đặt), đánh dấu good / bad / skip từ menu chuột phải trên đồ thị hoặc banner, banner hiện số revision còn lại và commit bad đầu tiên (nút "Show in history"), bisect run với một file script (phải có quyền thực thi) cùng tham số (có tiến trình; cảnh báo khi script nằm trong repo, đường dẫn tương đối coi như nằm trong repo; hủy thì phiên bisect vẫn còn và script dừng lại; nếu hủy đúng lúc git đang checkout, có thể còn file index.lock, cần xóa thủ công), reset
- Menu Tools trên toolbar: Apply patches, View patch file, Format patches, Archive, Start bisect
- Submodule: danh sách đệ quy với trạng thái (chưa init, up to date, có thay đổi, lệch commit, conflict) trong sidebar và nút Submodules trên toolbar (mở submodule hoặc quay về superproject); thêm (URL, đường dẫn, branch), init, sync URL, update (đệ quy, --remote, init, force; có tiến trình, hủy được, hủy giữa chừng thì không để lại submodule hỏng), xóa (deinit + rm + xóa bản sao repo trong .git/modules; khi repo có nhiều worktree thì bỏ qua deinit để không ảnh hưởng worktree khác); init, sync, update, xóa chỉ tác động lên submodule trực tiếp, với submodule lồng nhau thì mở repo cha của nó; thêm / xóa chỉ được stage, cần commit; URL dạng đường dẫn local bị git chặn từ các bản bảo mật tháng 10/2022 (2.30.6+, 2.38.1+) trừ khi đặt protocol.file.allow=always
- Tùy chọn "Update submodules after checkout and pull" (Settings › Remote): sau checkout / pull tự chạy submodule update (không --init) chỉ cho các submodule đã init mà commit được ghi trong superproject thay đổi qua thao tác đó (submodule lồng bên trong submodule được update cũng được update theo); submodule bạn tự chuyển commit sẽ không bị đặt lại; tắt mặc định
- Diff: tùy chọn hiện log commit của submodule (--submodule=log)
- Worktree: danh sách trong sidebar, thêm (branch có sẵn, branch mới, detached HEAD), mở, di chuyển, khóa / mở khóa, xóa (hỏi lại nếu còn thay đổi; worktree đang khóa phải mở khóa trước; worktree có chứa submodule chỉ xóa được sau khi xác nhận xóa bằng force), prune; không xóa / di chuyển được worktree đang mở; không di chuyển được worktree chính, worktree đang khóa và worktree có chứa submodule; mở app từ thư mục con của worktree phụ hoặc submodule vẫn tìm đúng repo
- Menu Repository trên toolbar: sửa .gitignore (có template theo ngôn ngữ/IDE/hệ điều hành), .git/info/exclude, .gitattributes, .mailmap, .git/config (config được kiểm bằng git trước khi ghi; mọi file ghi kiểu atomic, giữ CRLF, báo nếu file bị sửa từ bên ngoài trong lúc mở; không mở file không phải UTF-8 hoặc lớn hơn 1 MiB)
- Maintenance: nén database (git gc, aggressive, prune ngay — có xác nhận — hoặc không prune; hiện số object rời, số pack và dung lượng trước/sau; có tiến trình, hủy được); xóa index.lock (chỉ khi app không còn lệnh git nào đang chạy, hiện tuổi file, luôn hỏi xác nhận; không bao giờ tự xóa); xem và dừng các tiến trình git do app khởi chạy (không đụng git của chương trình khác)
- Khôi phục object bị mất (git fsck --no-reflogs): commit mất do reset --hard, stash đã drop, blob; xem nội dung, tạo branch / tag, lưu blob ra file
- Reflog của HEAD và từng branch (phân trang): checkout, reset, tạo branch, xem trong lịch sử
- Menu Tools: xóa branch cũ đã merge (lọc theo branch đích, số ngày, regex bảo vệ main/master/develop…; không bao giờ đưa vào branch hiện tại, branch đang checkout ở worktree khác hay branch chưa merge; tùy chọn xóa cả trên remote, mặc định tắt), tạo branch local tracking cho mọi branch của một remote, tìm file lớn trong toàn bộ lịch sử (theo ngưỡng MB, có tiến trình, hủy được; xem các commit chứa file)
- Mật khẩu / token trong URL không hiện trong thông báo lỗi, tiến trình và danh sách tiến trình (thay bằng ***)
- Thống kê (Tools › Statistics): số commit theo tác giả (có .mailmap, tùy chọn mọi branch / bỏ merge), số dòng code theo ngôn ngữ (bỏ qua thư mục chỉ định, tách dòng test); biểu đồ có chế độ bảng
- Impact graph: commit hoặc số dòng thay đổi theo tuần / tháng cho từng tác giả (tối đa 8 series: 7 tác giả nhiều nhất + Other khi có hơn 8 tác giả), đọc lịch sử dạng stream, có tiến trình, hủy được, tối đa 200 000 commit mới nhất
- Release notes: danh sách commit giữa hai revision, copy dạng text / Markdown / HTML
- Git-flow không cần cài git-flow: init (dùng các key gitflow.* như git-flow AVH), start / finish feature, release, hotfix (merge --no-ff, tag cho release/hotfix, xóa branch); finish dừng vì conflict thì giải quyết, commit rồi chạy Finish lần nữa
- Git LFS (chỉ hiện khi đã cài git-lfs: cài git-lfs từ https://git-lfs.com, sau đó Repository › Git LFS › Install Git LFS hooks): cài hook cho repo, track / untrack pattern (có lockable; chỉ untrack được pattern khai báo trong .gitattributes ở thư mục gốc), lock / unlock (cả force), fetch, pull
- Sparse checkout: chế độ cone (thư mục) hoặc pattern, sửa danh sách, tắt
- Gource: chạy gource cho repo nếu đã cài (có tham số thêm)
- Settings lưu trong file settings.json ở thư mục cấu hình của hệ điều hành (Linux ~/.config/consen-scribble, macOS ~/Library/Application Support/consen-scribble, Windows %AppData%\consen-scribble); ghi kiểu atomic, file hỏng được đổi tên giữ lại, file của bản mới hơn không bị ghi đè; cài đặt cũ trong trình duyệt được chuyển sang tự động
- Cài đặt riêng cho từng repo (độ dài dòng commit, tab, thước dọc, background fetch, cập nhật submodule…) ghi đè cài đặt chung, lưu trong .git/consen.json (dùng chung cho mọi worktree của repo, không bị clone/fetch mang đi)
- Giao diện sáng / tối / theo hệ thống, font và cỡ chữ cho code, ngày tương đối trong danh sách commit; màu các nhánh trên đồ thị và màu nhãn branch/tag chỉnh được theo từng theme
- Xác nhận: bật/tắt từng loại hộp xác nhận (hoặc tick "Don't ask again"); các thao tác mất dữ liệu không thể khôi phục (bỏ thay đổi chưa commit, clean, xóa index.lock, dừng tiến trình git) luôn hỏi; reset hard, tạo branch rỗng và hủy merge/rebase vẫn hỏi khi còn thay đổi chưa commit
- Phím tắt chỉnh được (đổi, xóa, khôi phục mặc định), báo trùng phím; F5 (làm mới) cố định, không gán lại được; phím tắt riêng của từng view (diff, stash, merge…) chỉ để xem, không sửa được
- Trang Git config: user.name/email, editor, merge tool / diff tool (đường dẫn, lệnh), commit template, xuống dòng (core.autocrlf), encoding, credential helper; phạm vi global, repo hiện tại, và system (chỉ xem); hiện giá trị đang được kế thừa từ phạm vi khác; dùng được cả khi chưa mở repo
- Proxy: đặt / gỡ http.proxy (global hoặc cho repo), không lưu mật khẩu
- Kiểm tra cài đặt khi khởi động: thiếu git, git cũ hơn 2.30 (kèm link tải), chưa đặt user.name/email (nút Fix… mở thẳng trang Git config); Settings › Advanced › Check now còn báo thêm khi chưa có merge tool
- Output history (Ctrl+Shift+O, menu Tools): 1000 lệnh git và script gần nhất, thời gian chạy, mã thoát, lỗi; URL có mật khẩu bị che
- Scripts: lệnh của người dùng với biến ({cBranch}, {cHash}, {sHash}, {sHashes}, {sMessage}, {sBranch}, {sTag}, {UserInput}, {WorkingDir}…), chạy từ menu Scripts, menu chuột phải trên danh sách commit, phím tắt, hoặc theo sự kiện trước/sau commit, checkout, pull, push, fetch và sau cập nhật submodule (script "before" lỗi thì dừng thao tác); chạy với cửa sổ tiến trình (hủy được) hoặc chạy nền; mặc định giá trị biến được truyền nguyên vẹn thành tham số của chương trình (không qua shell, không đặt biến môi trường), trừ khi chính chương trình đó lại phân tích tham số như mã (sh -c, cmd /c, powershell -Command, python -c, eval…) — với các trường hợp đó hãy bật "Run through shell" và dùng "$CONSEN_X" (sh -c, powershell -Command, cmd /c bị từ chối khi tham số mã chứa {biến}); khi bật "Run through shell", script không dùng {biến} mà đọc biến môi trường CONSEN_* (chỉ đặt các biến mà script nhắc tới) ("$CONSEN_SBRANCH" với sh, $env:CONSEN_SBRANCH với PowerShell); output script và lỗi đều được che mật khẩu trong URL
- Màn hình chào: ghim repo lên đầu, nhóm repo theo category (thêm, đổi tên, xóa, chuyển), mỗi repo hiện branch hiện tại
- Các lệnh git thay đổi repo chạy từ menu / hộp thoại chạy từng lệnh một; cửa sổ tiến trình fetch / pull / push và script không bị chặn bởi cơ chế này; danh sách branch/tag/stash/remote không lẫn dữ liệu khi đổi repo
- Remote: thêm / xóa / đổi tên, URL push riêng, fetch refspec, prune; tab Default pull đặt upstream cho từng branch
- Fetch: một hoặc mọi remote, tags, prune, unshallow; fetch nền định kỳ (không bao giờ hỏi mật khẩu; các prompt app không chặn được như mở khóa keyring của OS, keychain macOS, xác nhận của ssh-agent là giới hạn đã biết; remote cần mật khẩu làm fetch nền thất bại, lỗi hiện ở nút Fetch)
- Pull: merge / rebase / chỉ fast-forward / chỉ fetch, từ remote hoặc URL, auto stash (báo rõ khi stash bị conflict), prune
- Push: nhiều branch một lúc với tên branch remote khác, xóa branch remote, force-with-lease theo từng ref, --force-if-includes, mọi branch, tab Tags, --recurse-submodules, push một commit lên branch remote bất kỳ
- Thao tác remote có tiến trình và nút hủy; clone
- Hosting: nhận diện remote GitHub, GitLab, Azure DevOps, Bitbucket, Gitea (kể cả GitHub Enterprise, GitLab và Gitea tự host khai báo trong Settings › Hosting); mở commit, branch, tag, file, danh sách pull request hoặc tạo pull request trên trình duyệt (menu Hosting, menu chuột phải trên danh sách commit và cây file)
- GitHub: xem pull request (mô tả, diff, comment), fetch pull request về branch local, tạo pull request, fork (có thêm remote cho fork), thêm remote upstream cho repo fork, tìm repo trên GitHub từ hộp thoại Clone; tạo PR và fork luôn có bước xem lại đúng nội dung sẽ gửi
- Token GitHub / GitLab / Azure DevOps / Jenkins lưu trong keyring của hệ điều hành (nếu không có keyring thì chỉ giữ trong bộ nhớ đến khi đóng app); token chỉ gửi tới đúng máy chủ của nó, không hiện lại, không ghi vào log
- Build status: cột trạng thái build trên danh sách commit và tab Build cho GitHub Actions (kèm commit status của CI khác), GitLab CI, Azure Pipelines, Jenkins; tắt mặc định, khi bật chỉ hỏi máy chủ cho các commit đang hiện, và chỉ tự hỏi lại mỗi phút khi có build đang chạy và cửa sổ đang hiện
- Avatar tác giả: Gravatar, URL tùy chỉnh hoặc chữ viết tắt; tắt mặc định; ảnh tải qua app và lưu cache trên máy (7 ngày, tối đa 20 MB)
- Revision links: quy tắc regex → URL (ví dụ #123 → issue, mã Jira) cho mọi repo hoặc riêng từng repo, hiện thành link trong message commit
- Mạng: không gửi request nào khi chưa bật tính năng; dùng http.proxy của git (hoặc biến môi trường proxy), có timeout và nút hủy; request API hiện trong Output history
- Tab repository: mở nhiều repository trong một cửa sổ (Ctrl+Shift+T tab mới, Ctrl+PageUp / Ctrl+PageDown chuyển tab, Ctrl+W đóng tab); tại một thời điểm chỉ một repository đang hoạt động ở backend, nên chuyển tab sẽ mở lại repository của tab đó
- Console: terminal tích hợp cho từng tab repository, chạy ở thư mục của repo. Shell mặc định: Linux `$SHELL`, nếu không có thì `/bin/bash`, rồi `/bin/sh`; Windows `pwsh.exe`, rồi Windows PowerShell, rồi `%ComSpec%`, rồi `cmd.exe`; macOS `$SHELL -l`, nếu không có thì `/bin/zsh -l`. Đổi ở Cài đặt › Console (Settings › Console). `` Ctrl+` `` bật/tắt console; Ctrl+Shift+C copy khi đang chọn văn bản (không chọn thì phím đi tới shell), Ctrl+Shift+V paste; trên macOS Cmd+C (khi có vùng chọn) và Cmd+V cũng dùng được. Đóng tab sẽ dừng các tiến trình tab đó đã khởi chạy
- Merge editor: giải xung đột ngay trong app với ba phía Local / Base / Remote và phần Kết quả, chọn theo từng hunk; **Lưu (Save)** chỉ ghi file, **Lưu và đánh dấu đã giải quyết (Save and mark resolved)** ghi rồi `git add`. File nhị phân hoặc đã bị xóa ở một phía dùng hộp thoại riêng cho nhị phân / file bị xóa trong "Giải quyết xung đột merge". Symlink, file không phải UTF-8 hoặc lớn hơn 4 MiB vẫn mở editor nhưng editor báo "Tệp này không thể merge trong trình soạn thảo tích hợp" và có nút "Mở trong <tool>" (không tự chuyển). Chọn công cụ ở Cài đặt › Nâng cao › "Giải quyết xung đột merge bằng" (Settings › Advanced › Merge conflicts with)
- Dòng lệnh `consen` (xem mục bên dưới): mở repo và các hộp thoại từ terminal, chuyển tiếp vào cửa sổ đang chạy
- Kiểm tra bản cập nhật: tùy chọn, mặc định là hỏi (xem mục "Kiểm tra cập nhật" bên dưới)
- Ngôn ngữ: Cài đặt › Giao diện › Ngôn ngữ (Settings › Appearance › Language): Mặc định của hệ thống / English / Tiếng Việt

## Dòng lệnh (`consen`)

Cùng một binary dùng cho cả GUI và dòng lệnh. Cú pháp (đúng như `consen --help` in ra):

```
Usage: consen-scribble [command] [args]
  (no arguments)            start normally (restore tabs)
  <folder>                  same as: browse <folder>
  browse [path]             open the repository (History)
  commit [path]             open the Commit tab with the message focused
  pull [path] | push [path] open the Pull / Push dialog
  merge [path]              open the Merge dialog
  rebase [path]             open the Rebase dialog
  stash [path]              open Manage stashes
  mergeconflicts [path]     open Resolve merge conflicts (alias: mergetool)
  blame <file>              open File history on the Blame tab
  filehistory <file>        open File history
  clone [url]               open the Clone dialog (destination folder: the current directory)
  init [path]               open the Create repository dialog for path
  -h | --help | help        print usage, exit 0
  --version                 print "Consen - Scribble <version> (<commit>)", exit 0
Exit codes: 0 for help, version and a normal run; 2 for a usage error. A command forwarded to a running window exits with the window toolkit's code (1 on Linux, 0 on Windows and macOS).
```

- Chỉ chạy một cửa sổ (single instance): chạy lệnh lần nữa khi app đang mở thì lệnh được chuyển tiếp vào cửa sổ đó (kèm thư mục hiện tại để path tương đối đúng) và cửa sổ được đưa lên trước; không mở thêm tiến trình GUI.
- Cài `consen`: gói `.deb` / `.rpm` trên Linux tạo symlink `/usr/bin/consen` trỏ tới `/usr/bin/consen-scribble`. macOS và Windows chưa có bước cài tự động: trên macOS tự tạo symlink, ví dụ `sudo ln -s "/Applications/Consen - Scribble.app/Contents/MacOS/consen-scribble" /usr/local/bin/consen` (điều chỉnh đường dẫn theo nơi bạn cài app); trên Windows thêm thư mục chứa `consen-scribble.exe` vào biến `Path`.
- Mã thoát: `0` cho help, version và chạy bình thường; `2` khi sai cú pháp (usage error, in usage ra stderr); lệnh được chuyển tiếp vào cửa sổ đang chạy thoát với mã của toolkit cửa sổ do Wails trả về: `1` trên Linux, `0` trên Windows và macOS.
- Windows: binary là chương trình GUI-subsystem nên cmd.exe và PowerShell không chờ nó kết thúc; `--help` / `--version` vẫn in ra console (app gắn vào console cha) nhưng có thể in sau khi dấu nhắc lệnh đã quay lại. Chỉ thấy mã thoát khi chạy bằng `start /wait consen-scribble.exe ...` (cmd) hoặc `Start-Process -Wait -PassThru consen-scribble.exe ...` (PowerShell).

## Kiểm tra cập nhật

- Mặc định ở chế độ "hỏi" (ask): app **không gửi request nào** cho đến khi bạn chọn. Banner hỏi có ba lựa chọn: "Tự động kiểm tra" (bật; tối đa một lần mỗi ngày), "Không, cảm ơn" (tắt) và "Kiểm tra ngay" (một lần). Kiểm tra tự động chỉ chạy trên bản phát hành; bản dev không bao giờ tự kiểm tra. Nút "Kiểm tra bản cập nhật" (Check for updates) nằm ở Cài đặt › Giới thiệu (Settings › About).
- Chỉ gọi một endpoint: `https://api.github.com/repos/hugdx/consen-scribble/releases/latest` (bản release mới nhất, không tính draft / pre-release). Không gửi dữ liệu cá nhân, không có định danh người dùng; chỉ có User-Agent `Consen-Scribble/<version>`. Dùng http.proxy của git hoặc biến môi trường proxy như các tính năng mạng khác.
- App không tải hay cài gì: có bản mới thì chỉ hiện ghi chú phát hành và nút mở trang releases trong trình duyệt.

## Ngôn ngữ

Cài đặt › Giao diện › Ngôn ngữ (Settings › Appearance › Language): **Mặc định của hệ thống** (lấy ngôn ngữ ưu tiên đầu tiên của hệ thống thuộc danh sách hỗ trợ, nếu không có thì English), English, hoặc Tiếng Việt. Đổi có hiệu lực ngay, không cần khởi động lại. Bản dịch nằm ở `frontend/src/i18n/en.json` và `vi.json`.

## Giới hạn đã biết

- Một số chuỗi vẫn là tiếng Anh dù chọn Tiếng Việt: thông báo lỗi từ phía Go, output của git, và một số thông báo kiểm tra form / câu được dựng bởi các module thuần có từ trước M10 (lỗi của các `*Form`, ngày tương đối...).
- Console: ConPTY trên Windows và terminal trên macOS chưa được thử thủ công (chỉ có kiểm thử tự động và build chéo).
- Chưa làm: link, tìm kiếm và chia pane trong terminal; sửa kết quả merge tự do; mở nhiều repository song song ở backend; tự cài `consen` vào PATH trên macOS / Windows.

## Ảnh chụp màn hình

Các ảnh dưới đây chụp trên một repo demo (tác giả và dữ liệu là giả).

### Màn hình chào

Mở repo, tạo repo mới, clone, và danh sách repo gần đây.

![Màn hình chào](docs/screenshots/welcome.png)

### Lịch sử commit

Đồ thị commit của mọi branch; nhãn branch, remote và tag tô màu như Git Extensions (branch đang checkout in đậm có mũi tên). Bên trái là sidebar branch / remote / tag / stash, bên dưới là chi tiết commit.

![Lịch sử commit](docs/screenshots/history.png)

Tab **Diff** của commit: danh sách file thay đổi và diff từng file.

![Diff của commit](docs/screenshots/commit-diff.png)

Chuột phải trên commit: copy (tên branch/tag, hash, message, tác giả, ngày), checkout, tạo branch/tag, merge, rebase, cherry-pick, revert, reset, xóa branch/tag.

![Menu chuột phải trên commit](docs/screenshots/history-context-menu.png)

### Tag

| Tạo tag | Xóa tag |
|---|---|
| ![Tạo tag](docs/screenshots/create-tag.png) | ![Xóa tag](docs/screenshots/delete-tag.png) |

Tạo tag lightweight, annotated hoặc ký GPG (key mặc định hoặc chỉ định), tùy chọn push luôn lên remote. Xóa tag ở local, tùy chọn xóa cả trên remote.

### Branch và merge

| Menu branch trong sidebar | Merge |
|---|---|
| ![Menu branch](docs/screenshots/branches-sidebar.png) | ![Merge](docs/screenshots/merge.png) |

### Commit (stage theo file / theo hunk)

Thay đổi chưa stage và đã stage, stage/discard từng hunk ngay trên diff, commit / amend / sign-off.

![Commit và stage](docs/screenshots/commit-staging.png)

### Stash

Xem nội dung từng stash, apply / pop / drop.

![Quản lý stash](docs/screenshots/stashes.png)

### Remote

| Push | Quản lý remote |
|---|---|
| ![Push](docs/screenshots/push.png) | ![Remotes](docs/screenshots/remotes.png) |

| Clone | About |
|---|---|
| ![Clone](docs/screenshots/clone.png) | ![About](docs/screenshots/about.png) |

## Yêu cầu

Chung: **git >= 2.30** đã cài đặt (ứng dụng tự tìm ở các vị trí cài đặt phổ biến nếu PATH thiếu).

- Tùy chọn: git-lfs (tính năng Git LFS; cài từ https://git-lfs.com rồi bấm Repository › Git LFS › Install Git LFS hooks), gource (Tools › Gource).

| OS | Chạy ứng dụng | Build từ mã nguồn |
|---|---|---|
| Windows 10/11 | Bản portable (`consen-scribble.exe`) cần WebView2 đã có sẵn (có sẵn trên Windows 11 và hầu hết Windows 10 đã cập nhật); bộ cài NSIS tự cài WebView2 nếu thiếu | Go, Node.js 22, wails3 CLI (chỉ để tạo asset Windows/macOS) |
| macOS 12.0+ | — | Go, Node.js 22, wails3 CLI, Xcode Command Line Tools |
| Linux | Cài bằng gói `.deb`/`.rpm`: apt/dnf tự kéo `libgtk-3` + `libwebkit2gtk-4.1` | Docker + Node.js (không cần sudo), hoặc Go + gói dev bên dưới (Wails v3 cần WebKit2GTK **4.1**; 4.0 không còn được hỗ trợ) |

WebKit không nhúng tĩnh được vào binary (WebKitGTK gồm nhiều thư viện và tiến trình con riêng), nên trên Linux ta khai báo nó là dependency của gói cài đặt.

Gói dev trên Linux (chỉ cần khi build không dùng Docker):

- Debian/Ubuntu: `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`
- Fedora: `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- Arch: `sudo pacman -S base-devel gtk3 webkit2gtk-4.1`

## Build và chạy

```sh
# macOS / Linux
scripts/build.sh        # kết quả trong build/bin
scripts/dev.sh          # Vite + go run (frontend hot reload; đổi code Go thì chạy lại)
```

```sh
# Linux, không cần sudo hay gói -dev: build trong Docker (Debian 12, chạy được trên hầu hết distro)
scripts/build-linux-docker.sh            # -> build/bin/consen-scribble
scripts/build-linux-docker.sh --package  # -> thêm build/dist/*.deb và *.rpm
sudo apt install ./build/dist/consen-scribble_*_amd64.deb   # apt tự cài WebKitGTK nếu thiếu
```

```powershell
# Windows
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 [-Arch arm64] [-Nsis]   # -Nsis: thêm bộ cài (cần makensis)
```

Thủ công: Linux chỉ cần `go build -tags production,gtk3` trong thư mục `backend/` (sau khi `npm run build` ở `frontend/`). CLI `wails3` chỉ cần cho asset macOS/Windows: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` (trên Linux thêm `-tags gtk3`). Đừng dùng lệnh build/dev của bản Wails cũ (v2); hãy dùng các script trong `scripts/`.

Lưu ý khi nâng cấp từ bản Wails 2: origin của webview đổi, nên localStorage (danh sách tab đang mở, trạng thái sidebar, chế độ xem file) có thể mất một lần, không có bước migrate. Trong lúc nâng cấp, một bản v2 đang chạy và lần chạy v3 không nhìn thấy nhau (single instance). Trên Linux không có D-Bus session bus thì app vẫn chạy nhưng không có single instance. Khi thoát, mỗi bước dọn dẹp bị giới hạn 4 giây và toàn bộ tối đa 10 giây. Bộ cài Windows giữ tên file cài đặt `Consen - Scribble.exe`; bản portable là `consen-scribble.exe`.

Kiểm thử (frontend build trước vì `main.go` nhúng `frontend/dist`): `cd frontend && npx tsc --noEmit && npm test && npm run build`, rồi `cd backend && gofmt -l . && go vet -tags gtk3 ./... && go test -tags gtk3 ./...` (trên Linux bắt buộc có `-tags gtk3`; kèm `go test -tags gtk3 -race ./internal/tests/terminal/ ./internal/tests/clireq/ ./internal/tests/updates/ ./internal/tests/lifecycle/`), và build chéo `CGO_ENABLED=0 GOOS=windows go build -ldflags -H=windowsgui -o /dev/null .` (macOS kiểm tra chéo không cgo: `CGO_ENABLED=0 GOOS=darwin go vet -tags purego ./...`). CI (`.github/workflows/build.yml`) build trên cả 3 hệ điều hành.

### Version build

Version hiển thị trong Cài đặt › Giới thiệu (Settings › About) được gắn vào binary lúc build qua `-ldflags -X main.version=...` (xem `version.go`, `scripts/version.sh`):

- Biến môi trường `VERSION` nếu có: `VERSION=1.2.0 scripts/build.sh` (Windows: `$env:VERSION='1.2.0'`).
- Nếu không: tag git gần nhất dạng `v*` (`v1.2.0` → `1.2.0`; sau tag thêm `-N-gHASH`, có thay đổi chưa commit thêm `-dirty`).
- Không có tag: `info.version` trong `build/config.yml` + `-dev`.

### Phát hành (GitHub Release)

`.github/workflows/release.yml` tự build và tạo Release khi đẩy tag:

```sh
git tag v1.0.0 && git push origin v1.0.0       # Release v1.0.0
git tag v1.1.0-beta.1 && git push --tags        # có dấu "-" => pre-release
```

| Nền tảng | File |
|---|---|
| Windows x64 / ARM64 | `consen-scribble-<ver>-windows-<arch>-setup.exe` (NSIS), `...-portable.zip` |
| macOS universal (Intel + Apple Silicon) | `.dmg`, `.zip` (chưa ký/notarize) |
| Linux amd64 / arm64 | `.deb`, `.rpm`, `.tar.gz` |

Kèm `SHA256SUMS.txt`. Chạy tay từ tab *Actions → release → Run workflow* chỉ build artifact, không tạo Release.

## Cấu trúc dự án

```
backend/                Toàn bộ code Go (chỉ có go.mod, không còn file cấu hình Wails riêng)
backend/main.go, app*.go  Wails app + các binding Go gọi từ frontend
backend/internal/git/   Runner (os/exec), parser, DTO dùng chung, định vị git (locate.go)
build/                  Metadata sản phẩm (config.yml) và tài nguyên nền tảng (icon, manifest, Info.plist, NSIS)
backend/appicon.png     Bản sao build/appicon.png (go:embed không đọc được ../build; có test kiểm tra đồng bộ)
frontend/src/           React + TypeScript (api/, state/, components/, features/); build ra backend/frontend/dist
scripts/                Script build/dev
```

## Xác thực (credentials)

Ứng dụng không tự lưu mật khẩu git; riêng token của GitHub / GitLab / Azure DevOps / Jenkins (dùng cho pull request và build status) được lưu trong keyring của hệ điều hành. Mọi lệnh chạy với `GIT_TERMINAL_PROMPT=0` nên git không bao giờ chờ prompt ẩn. HTTPS dùng credential helper của hệ thống (Git Credential Manager, osxkeychain, libsecret...), SSH dùng `ssh-agent`/khóa đã cấu hình. Nếu chưa cấu hình, thao tác remote sẽ báo lỗi thay vì treo.

## Lộ trình

| Mốc | Nội dung | Trạng thái |
|---|---|---|
| M10 | Tab repository, Console (terminal tích hợp), merge editor 3 phía, dòng lệnh `consen` + single instance, kiểm tra cập nhật, i18n (vi/en) | Xong |

Còn lại (xem "Giới hạn đã biết"): dịch lỗi từ Go và các thông báo của module thuần, cài `consen` vào PATH trên macOS / Windows, link / tìm kiếm / chia pane trong terminal, sửa kết quả merge tự do, nhiều repository chạy song song. Hộp thoại nhập passphrase SSH đã có; đăng nhập HTTPS qua hộp thoại trong app vẫn là việc còn mở.
