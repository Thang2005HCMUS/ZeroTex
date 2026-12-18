# Hướng dẫn sử dụng ZeroTeX (`GUIDE.VN.md`)

> *[English](./GUIDE.md) | Tiếng Việt*

Tài liệu này hướng dẫn chi tiết cách cài đặt, cấu hình và vận hành **ZeroTeX** — công cụ CLI giả lập Overleaf chạy trên GitHub Actions.

---

## 1. Kiến trúc hoạt động

```text
[Local .tex] --(zerotex compile / git push)--> [GitHub Actions: TinyTeX + Cache]
                                                            |
                                                (xuất main.pdf + main.synctex.gz)
                                                            v
[VS Code LaTeX Workshop] <---(SyncTeX 2 chiều)--- [zerotex poll -> /dev/shm hoặc %TEMP%]
```

1. Bạn chỉnh sửa file `.tex` trên máy cá nhân.
2. `zerotex compile` thực hiện `git add`, `commit` và `push` để kích hoạt workflow GitHub Actions.
3. GitHub Actions biên dịch bằng **TinyTeX** (có cache `~/.TinyTeX` và tự động cài bù gói `.sty` bị thiếu), xuất ra `main.pdf` và `main.synctex.gz`.
4. `zerotex poll` kiểm tra trạng thái build định kỳ, tự động tải artifact về ghi đè trong thư mục tạm (RAM disk `/dev/shm` trên Linux hoặc `%TEMP%` trên Windows) và sửa lại đường dẫn trong `main.synctex.gz` cho khớp với máy local.

---

## 2. Yêu cầu hệ thống

- Đã cài **`git`** và cấu hình SSH key hoặc Git Credential Helper để `git push` được lên GitHub.
- Tài khoản GitHub.
- (Khuyên dùng) **VS Code** (hoặc IDE tương thích) + extension **LaTeX Workshop** để xem PDF và dùng SyncTeX 2 chiều.
- **Không cần** cài `texlive`, `miktex`, `latexmk`, hay `gh` CLI.

---

## 3. Cài đặt / Build từ mã nguồn

Yêu cầu Go >= 1.21:

```bash
cd zerotex

# Build cho Linux
go build -o bin/zerotex .

# Cross-compile cho Windows (64-bit)
GOOS=windows GOARCH=amd64 go build -o bin/zerotex.exe .
```

Đưa file `zerotex` (hoặc `zerotex.exe`) vào `PATH` để gọi từ bất kỳ thư mục nào.

---

## 4. Đăng nhập GitHub (`zerotex auth`)

ZeroTeX hỗ trợ 3 cách xác thực:

1. **Dùng Personal Access Token (PAT):**
   Tạo GitHub Classic Token với quyền `repo` và `workflow` (hoặc Fine-grained Token có quyền `Actions: Read/Write` và `Contents: Read/Write`), rồi chạy:
   ```bash
   zerotex auth login --token <YOUR_TOKEN>
   ```
2. **Import nhanh từ `gh` CLI (nếu máy đã đăng nhập `gh`):**
   ```bash
   zerotex auth login --from-gh
   ```
3. **OAuth Device Flow (nếu bạn tự đăng ký GitHub OAuth App):**
   ```bash
   zerotex auth login --client-id <OAUTH_CLIENT_ID>
   ```

Kiểm tra trạng thái đăng nhập:
```bash
zerotex auth status
```

**Nơi lưu thông tin đăng nhập:**
- **Linux:** `~/.config/zerotex/credentials.json`
- **Windows:** `C:\Users\<TenUser>\AppData\Roaming\zerotex\credentials.json`
- Hoặc truyền qua biến môi trường `ZEROTEX_TOKEN` / `GITHUB_TOKEN`.

---

## 5. Khởi tạo dự án (`zerotex init`)

Trong thư mục dự án mới (hoặc thư mục đã có code):

```bash
zerotex init --name my-paper --src-dir src --branch main --private
```

Các tùy chọn chính:
- `--name`: Tên dự án / tên repo GitHub (mặc định là tên thư mục hiện tại).
- `--src-dir`: Thư mục chứa mã nguồn LaTeX (mặc định `src`).
- `--branch`: Nhánh Git mặc định (mặc định `main`).
- `--private`: Tạo repo private trên GitHub (mặc định `true`; truyền `--private=false` để tạo public).
- `--no-remote`: Chỉ khởi tạo ở local, bỏ qua bước tạo repo trên GitHub.
- `--ram`: Lưu PDF/SyncTeX trên RAM (`/dev/shm` trên Linux, `%TEMP%` trên Windows) kèm symlink `ram_tmp` thay vì lưu trên disk tại `out/`.

Lệnh `init` sẽ tự động tạo:
- `zerotex.json`: File cấu hình dự án.
- `.github/workflows/zerotex.yml`: Workflow CI/CD (TinyTeX + Cache + SyncTeX).
- `.vscode/settings.json`: Cấu hình sẵn cho LaTeX Workshop.
- `.gitignore`: Ẩn `.vscode/` và `ram_tmp` khỏi Git.
- Symlink `ram_tmp` trỏ về thư mục output trên RAM (trên Linux).
- File mẫu `src/main.tex` (nếu chưa tồn tại).

---

## 6. Cấu hình nâng cao (`zerotex.json` & `zerotex config`)

Ví dụ nội dung file `zerotex.json`:

```json
{
  "project_name": "my-paper",
  "repo": "username/my-paper",
  "branch": "main",
  "src_dir": "test-latex",
  "root_file": "main.tex",
  "workflow": ".github/workflows/zerotex.yml",
  "artifact": "zerotex-pdf",
  "out_dir": "out",
  "synctex": true,
  "interval_sec": 10
}
```

Khi bạn chỉnh sửa `zerotex.json` (hoặc tạo một file `custom-config.json` mới), chạy lệnh sau để áp dụng lại thư mục output, symlink (nếu có), `.vscode/settings.json` và file workflow (nếu file workflow đã tồn tại thì **giữ nguyên**, không ghi đè pipeline tùy chỉnh của bạn):

```bash
zerotex config -f custom-config.json
```

**Chế độ lưu trữ (`out_dir` & `ram`):**
- **Mặc định (lưu trên Disk):** Nếu `out_dir` không được khai báo và `ram` là `false`, file PDF/SyncTeX mặc định lưu vào thư mục `out/` trong dự án (tự động thêm vào `.gitignore`), không tạo symlink.
- **Tùy chọn lưu trên RAM (`"ram": true` hoặc `zerotex init --ram`):**
  - **Linux:** `/dev/shm/zerotex_<project_name>` (nằm hoàn toàn trên RAM) kèm symlink `ram_tmp`.
  - **Windows:** `C:\Users\<TenUser>\AppData\Local\Temp\zerotex_<project_name>`.

*(Lưu ý: TinyTeX chỉ là template CI/CD mặc định; bạn có thể trỏ `"workflow"` và `"artifact"` trong `zerotex.json` tới bất kỳ workflow GitHub Actions tùy chỉnh nào như `xu-cheng/latex-action`, `tectonic`, `xelatex`, `lualatex`...)*

*(Ghi chú Windows: Nếu tài khoản Windows không bật Developer Mode để tạo symlink `ram_tmp`, `zerotex` tự động trỏ `latex-workshop.latex.outDir` trong `.vscode/settings.json` thẳng tới đường dẫn `%TEMP%\zerotex_<project_name>`.)*

---

## 7. Quy trình làm việc hằng ngày

### Cách 1: Chạy polling ngầm + compile tách biệt (giống Overleaf)
```bash
# Bật tiến trình polling chạy ngầm (mặc định mỗi 10s)
zerotex poll -d

# Sửa file .tex, sau đó đẩy lên GitHub để compile
zerotex compile -m "update chapter 2"

# Xem trạng thái daemon và build mới nhất
zerotex status

# Tắt tiến trình polling ngầm khi làm xong
zerotex stop
```

### Cách 2: Chạy polling trực tiếp trên terminal
```bash
zerotex poll --interval 10
```
Nhấn `Ctrl+C` để dừng.

### Cách 3: Compile đồng bộ (không cần bật polling)
```bash
zerotex compile -m "fix equation" --wait
```
Lệnh này sẽ push, chờ GitHub Actions chạy xong và tải ngay PDF + SyncTeX về `out_dir` rồi thoát.

### Xem log khi build bị lỗi
```bash
zerotex log
# Hoặc xem log của một run cụ thể:
zerotex log --run 123456789 --tail 100
```

---

## 8. Sử dụng SyncTeX 2 chiều trong VS Code

1. Cài extension **LaTeX Workshop**.
2. Mở file `main.tex` (hoặc file chương bất kỳ trong `src_dir`), bấm biểu tượng **View LaTeX PDF** ở góc trên bên phải.
3. Thao tác:
   - **Từ PDF $\rightarrow$ Code:** Giữ `Ctrl` + Click chuột trái vào một đoạn chữ trên PDF để nhảy tới đúng dòng `.tex`.
   - **Từ Code $\rightarrow$ PDF:** Đặt con trỏ ở dòng `.tex` và nhấn `Ctrl+Alt+J` để cuộn PDF tới vị trí tương ứng.

---

## 9. Xử lý sự cố thường gặp

- **Build lỗi thiếu gói `.sty`:** Workflow mặc định tự đọc `*.log`, tra tên gói qua `tlmgr search --global --file` và cài bù tối đa 5 lần. Nếu vẫn thiếu gói ngôn ngữ `babel` (ví dụ `Unknown option 'french'`), hãy thêm `babel-french` vào danh sách `tlmgr install` trong `.github/workflows/zerotex.yml`.
- **PDF trong tab VS Code không tự cập nhật:** Một số bản viewer giữ cache khi file bị ghi đè quá nhanh; hãy bấm nút Reload trên thanh công cụ PDF viewer hoặc đóng tab PDF mở lại.
- **`zerotex poll -d` báo đã chạy nhưng thực tế đã tắt:** Chạy `zerotex stop` để dọn file PID cũ rồi bật lại `zerotex poll -d`.
