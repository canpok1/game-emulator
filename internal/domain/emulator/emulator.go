// Package emulator は、どのハードでも同じ使い方になるエミュレータの機能を持つ。
//
// ハード（internal/domain/nes など）は machine の interface だけを通して使い、個々のハードは import しない。
// ハードは cmd/ が Catalog に登録する（docs/development/architecture.md）。
// session・catalog・script・state などはパッケージを分けずファイルで分ける。
package emulator
