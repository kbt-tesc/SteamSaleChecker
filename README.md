# SteamSaleChecker

> Built with **Gemini 4 Neon** (Google Antigravity)

Steam の現在セール中のゲームを **日本円（JPY）・日本語タイトル優先** で一覧表示し、**日本のデベロッパー／海外のデベロッパー** で絞り込める Windows 向けデスクトップアプリ（Go + Fyne）です。

## 主な機能

- **Steam セール一覧取得 ＆ 過去最安値表示（APIキー不要で動作）**
  - 日本向けの元値・セール価格・値引き率（`% OFF`）・セール終了カウントダウン・レビュー評価を表示
  - IsThereAnyDeal / Augmented Steam 連携による **Steam 過去最安値・過去最大割引率・記録日** の自動表示（現在価格が過去最安と一致・更新した場合は **`★過去最安`** / **`★最安更新`** バッジ表示）
  - 50 / 100 / 200 / 500 件単位でのページングおよび「+さらに追加」読み込みに対応
  - 一覧・詳細ペインともにマウスホイール 3 倍速スクロール対応
- **日本デベロッパー判定 ＆ 根拠表示**
  - 販売元（`publishers`）ではなく **開発元（`developers`）のみ** で判定するため、**日本パブリッシャー × 海外デベロッパー** の作品を誤って日本開発に含めません
  - 4層の判定ロジック（手動補正 → 内蔵辞書 → Wikidata 辞書 → 文字種判定）と、一覧・詳細パネルでの判定根拠・判定ログ表示
  - 詳細パネルからワンクリックで開発元を「日本 / 海外」へ手動補正（`data/overrides.json` に保存）
- **豊富な検索条件 ＆ フィルター**
  - 開発元（すべて / 日本開発のみ / 海外開発のみ / 未判定のみ / 日本＋未判定）
  - 日本語タグ選択（さらに検索欄にタグ名をスペース区切りで入力すると Steam 全400種以上のタグで複数 AND 検索可能）
  - **コントローラー対応**（すべて / フルコントローラー / コントローラー対応）・**VR対応**（すべて / VR対応 / VR専用）の Steam サーバー側検索
  - 最低割引率（1%〜**90%以上**）・価格上限（¥500〜¥5,000以下）・レビュー評価・並び替え
- **Steam アカウント連携（任意）**
  - Steam Web API キーと SteamID（またはプロフィールURL／カスタムID）を `data/config.json` にローカル保存
  - **所持済みゲームの除外（「所持済みを隠す」）・「所持済」バッジ表示**
  - **ウィッシュリスト連携**（「★WL」バッジ表示に加え、**ウィッシュリスト（セール中）／ウィッシュリスト（全件）** 専用モードで Steam トップ圏外の登録作も漏れなく確認可能）
- **リッチな詳細パネル**
  - Steam ページ「このゲームについて」全文を日本語禁則処理・見出し／箇条書きスタイル付きで表示
  - ヘッダー＆スクリーンショットの大型プレビュー（クリックでフルHD拡大ライトボックス表示）
  - トレーラー動画サムネイル（クリックで Edge / Chrome のアドレスバー無し専用ウィンドウで HLS 再生）
  - Steam ストア／Steam クライアント（`steam://`）／SteamDB 最安履歴／URL コピーボタン、ダーク・ライトテーマ切替、`Ctrl+F` / `Ctrl+R` ショートカット
- **まとめ画像・リスト作成（別ウィンドウ）**
  - メイン画面の右クリックメニュー（1クリック即追加可）または詳細パネルの **「リストに追加」** から、名前を付けた複数リスト（`data/lists.json`）へゲームを登録・管理
  - Steam 上位 2 タグ・元値／セール価格・ステータスバッジ（`日本語対応` / `最安値` / `最安更新` / `コントローラー対応` / `VR対応` / `早期アクセス`）を自動抽出し、ゲームごとに任意の見出し・紹介本文を執筆・保存可能（リスト単位で「同じタイトルの重複追加を許可」ON/OFF にも対応）
  - グリッド列数（1〜6列）、余白・背景色（全カラーコード欄にカラーピッカー付き）・角丸・シャドウ・はみ出し処理（クリップ／インセット）、サムネイル表示方法（幅合わせ縮小／枠いっぱい拡大）、元価格／新価格スタイル（斜線・取り消し線・背景色・文字色・太字）、タイトル／見出し／本文の Windows 日本語フォント・サイズ・行高、ステータスバッジの配置・表示ラベル・背景色をライブプレビュー付きで細かくカスタマイズ可能
  - 出力画像サイズ（px）をリアルタイム表示し、Windows 標準の保存ダイアログ（マイドキュメント既定）＋進捗バー付きで高解像度 PNG を書き出し

---

## 使い方（リリース版 ZIP）

1. [Releases](https://github.com/kbt-tesc/SteamSaleChecker/releases) ページから最新の `SteamSaleChecker-v*-windows-amd64.zip` をダウンロードして展開します。
2. 必要に応じて `SHA256SUMS.txt` でハッシュを検証します（PowerShell: `Get-FileHash SteamSaleChecker-*.zip -Algorithm SHA256`）。
3. `SteamSaleChecker.exe` を起動します。
   - 初回から同梱の Wikidata 辞書（`data/wikidata_cache.json`）が読み込まれ、そのままセール一覧を取得できます。
   - 最新の Wikidata 辞書に更新したい場合は、画面上部の **「WD更新」** ボタンを押してください。

### Steam アカウント連携（所持済み除外・ウィッシュリスト表示）
1. 画面上部の **「Steam連携」** ボタンを開きます。
2. Steam Web API キー（[取得ページ](https://steamcommunity.com/dev/apikey)）と、ご自身の SteamID64（17桁）またはプロフィール URL（`https://steamcommunity.com/id/...`）を入力し **「保存して接続テスト」** を押します。
   - ※ 所持ゲーム・ウィッシュリストを取得するには、Steam のプライバシー設定で **「ゲームの詳細」を「公開」** にしておく必要があります。
   - ※ 設定はローカルの `data/config.json` に保存されます。

---

## ソースからのビルド方法（Windows）

### 必要環境
- Go 1.24 以上
- MinGW-w64 GCC（Fyne の CGO ビルドに必要。例: `winget install --id=BrechtSanders.WinLibs.POSIX.UCRT -e`）

### ビルド手順
```powershell
# 通常ビルド
.\build.ps1

# リリースビルド（シンボル除去・-trimpath 付き）
.\build.ps1 -Release
```

> アイコンを差し替えたい場合は `assets/icon.png` を置き換えて `.\build.ps1` を実行すると、マルチ解像度 `assets/icon.ico` と Windows リソース（`.syso`）も自動更新されます。

### テスト実行
```powershell
go test -v ./...
```

---

## 日本デベロッパー判定の仕組み

上から順に最初に一致した層で確定します：

1. **手動設定**（`data/overrides.json`）
2. **内蔵辞書**（国内大手・中堅・英語名インディー / 主要海外スタジオ）
3. **Wikidata 開発元辞書**（企業 `P17`・個人開発者 `P27`、スペース／ハイフン揺れ吸収）
4. **開発元名の文字種判定**（ひらがな・カタカナ・日本法人表記 → 日本 / ハングル・中華圏スタジオ表記 → 海外 / 漢字のみは誤判定防止のため未判定）
5. **Wikidata AppID 一致**（`P1733` 経由。海外開発元混在作やローカライズ専業会社由来は除外）
6. **未判定**（上記いずれにも非該当）

---

## データソース ＆ ライセンス

- Development: Google Antigravity (**Gemini 4 Neon**) で開発
- Store / Game metadata: Steam Store API (`store.steampowered.com` / `api.steampowered.com`)
- Historical lowest prices: [IsThereAnyDeal](https://isthereanydeal.com/) / Augmented Steam API
- Developer country data: [Wikidata](https://www.wikidata.org/) (CC0)
- License: [MIT License](LICENSE)
