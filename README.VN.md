# ZeroTeX

> *[English](./README.md) | Tiếng Việt*

> **Overleaf Simulator CLI** — Viết LaTeX trên máy local **không cần cài đặt TeX Live**, biên dịch từ xa qua GitHub Actions (mặc định TinyTeX + Cache + SyncTeX, tùy chỉnh tự do qua CI/CD) và tự động đồng bộ PDF & SyncTeX về máy (mặc định lưu trên disk `out/`, hoặc tùy chọn lưu trên RAM `/dev/shm`).

## Tính năng chính

- **0 MB TeX trên máy local:** Toàn bộ biên dịch chạy trên GitHub Actions với TinyTeX + cache (~20–30s mỗi lần build).
- **Single binary đa nền tảng:** Viết bằng Go thuần, không phụ thuộc `gh` CLI hay runtime ngoài.
- **SyncTeX 2 chiều:** Tự động rewrite đường dẫn trong `.synctex.gz` để `Ctrl+Click` trên PDF nhảy thẳng tới đúng dòng `.tex` trong VS Code (LaTeX Workshop).
- **Tùy chọn lưu trên RAM:** Mặc định lưu trên disk tại `out/` (đã thêm vào `.gitignore`); thêm cờ `--ram` (hoặc `"ram": true`) nếu muốn lưu trên `/dev/shm/zerotex_<project>` (Linux) hoặc `%TEMP%\zerotex_<project>` (Windows) kèm symlink `ram_tmp`.
- **Chạy ngầm hoặc đồng bộ:** Hỗ trợ `zerotex poll -d` (daemon có quản lý PID) và `zerotex compile --wait`.

## Quickstart

```bash
# 1. Đăng nhập GitHub
zerotex auth login --from-gh   # hoặc: zerotex auth login --token <PAT>

# 2. Khởi tạo dự án mới (tạo repo GitHub + zerotex.json + CI/CD + .vscode)
zerotex init --name my-paper

# 3. Bật polling ngầm
zerotex poll -d

# 4. Sửa file .tex và biên dịch
zerotex compile -m "update section 1"
```

## Tài liệu chi tiết

Xem hướng dẫn đầy đủ từ cài đặt, cấu hình `zerotex.json`, SyncTeX đến xử lý lỗi tại **[GUIDE.VN.md](./GUIDE.VN.md)** (English guide: [GUIDE.md](./GUIDE.md)).
