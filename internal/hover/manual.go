package hover

import (
	"database/sql"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/Tusk-PHP/lsp/internal/symbols"
	_ "modernc.org/sqlite"
)

var (
	manualDb   *sql.DB
	manualStmt *sql.Stmt
	ch         chan os.Signal
	closeOnce  sync.Once
)

const manualDbPath = "php-lsp-manual.db"

func init() {
	prepareDatabase()
}

func prepareDatabase() {
	path, _ := os.Executable()
	fullpath := filepath.Join(filepath.Dir(path), manualDbPath)
	if _, err := os.Stat(fullpath); err != nil {
		return
	}

	dsn := "file:" + fullpath + "?mode=ro&immutable=1"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return
	}

	stmt, err := db.Prepare("SELECT title,manual FROM api WHERE name=?")
	if err != nil {
		_ = db.Close()
		return
	}

	manualDb = db
	manualStmt = stmt

	ch = make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-ch
		signal.Stop(ch)
		CloseManualDb()
	}()
}

func CloseManualDb() {
	closeOnce.Do(func() {
		if manualStmt != nil {
			_ = manualStmt.Close()
			manualStmt = nil
		}
		if manualDb != nil {
			_ = manualDb.Close()
			manualDb = nil
		}
	})
}

func getManual(sym *symbols.Symbol) string {
	if manualStmt == nil {
		return ""
	}

	if sym.Source != symbols.SourceBuiltin ||
		(sym.Kind != symbols.KindFunction && sym.Kind != symbols.KindMethod &&
			sym.Kind != symbols.KindClass && sym.Kind != symbols.KindInterface) {
		return ""
	}

	symbol := strings.ToLower(sym.FQN)
	switch sym.Kind {
	case symbols.KindFunction:
		symbol = "function." + symbol
	case symbols.KindClass:
		symbol = "class." + symbol
	case symbols.KindInterface:
		symbol = "class." + symbol
	case symbols.KindMethod:
		symbol = strings.ReplaceAll(symbol, "::__", ".")
		symbol = strings.ReplaceAll(symbol, "::", ".")
	}

	symbol = strings.ReplaceAll(symbol, "_", "-")
	symbol = strings.ReplaceAll(symbol, "\\", "-")

	rows, err := manualStmt.Query(symbol)
	if err != nil {
		return ""
	}
	defer rows.Close()

	var title, manual string
	if rows.Next() {
		if err := rows.Scan(&title, &manual); err != nil {
			return ""
		}
	}
	// 不要漏掉游标层错误
	if err := rows.Err(); err != nil {
		return ""
	}
	s := strings.TrimSpace(title + "\n\n" + manual)
	if s == "" {
		return ""
	}
	return "\n\n---\n### " + s + "\n\n"
}

func (p *Provider) formatManual(sym *symbols.Symbol) string {
	if sym == nil {
		return ""
	}
	return getManual(sym)
}
