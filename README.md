# rss-tui

<img width="971" height="226" alt="app_tui" src="https://github.com/user-attachments/assets/07fbcaeb-0e8c-4985-b21d-5b61e8fdcde6" />

Go (`Bubble Tea` + `lipgloss` + `gofeed`) で作った、ターミナル上でRSS/Atomフィードを閲覧できるTUIアプリです。
代替画面（AltScreen）と縦スクロールに対応しており、ターミナルのスクロール履歴を汚さずに記事一覧や概要を確認できます。

## 機能

- RSS / Atom フィードの取得・パース（`gofeed`）
- 公開日・概要（HTMLタグ除去・整形）の表示
- ターミナルサイズ（`tea.WindowSizeMsg`）に応じた表示幅・折り返しの自動調整
- 記事一覧の縦スクロール制御（`AltScreen` 有効）
- 画像URLを含む記事への `[IMG]` バッジ表示
- キー操作による記事URL / 画像URLのブラウザ起動
- `-u` / `--url` フラグ（または位置引数）でのフィードURL指定

## インストール・ビルド

```bash
go mod tidy
go build -o rss-tui .
```

または直接実行できます。

```Bash
go run . -u [https://go.dev/blog/feed.atom](https://go.dev/blog/feed.atom)
```

## 使い方

```Bash
# オプションでフィードURLを指定
./rss-tui -u [https://zenn.dev/feed](https://zenn.dev/feed)
./rss-tui --url [https://go.dev/blog/feed.atom](https://go.dev/blog/feed.atom)

# 位置引数でも指定可能（-u / --url が優先されます）
./rss-tui [https://zenn.dev/feed](https://zenn.dev/feed)

# 引数なしの場合はデフォルトのフィードを読み込みます
./rss-tui
```

## キーバインド

| _キー_  | _操作_                                                 |
| ------- | ------------------------------------------------------ |
| j / ↓   | カーソルを下に移動                                     |
| k / ↑   | カーソルを上に移動                                     |
| Enter   | 選択中の記事の詳細（公開日・概要・URL・画像URL）を表示 |
| Esc / c | 詳細表示を閉じる                                       |
| o       | 記事URLをブラウザで開く                                |
| i       | 画像URLをブラウザで開く（画像がある場合）              |
| r       | フィードを再取得                                       |
| q       | Ctrl+C,アプリを終了                                    |

