// physiobase – Wissensdatenbank für die Physiotherapie.
//
//	physiobase                        Server starten (Konfiguration über PHYSIOBASE_*)
//	physiobase version [--json]       Version und Build-Commit ausgeben
//	physiobase hash-password          bcrypt-Hash für PHYSIOBASE_PASSWORD_HASH (Passwort über stdin)
//	physiobase healthcheck            /healthz prüfen (für den Container-HEALTHCHECK)
//	physiobase seed-assessments       mitgelieferte Assessments nachtragen (idempotent)
//	physiobase restore-check <datei>  Backup isoliert wiederherstellen und prüfen (--json)
//	physiobase restore <datei>        geprüftes Backup offline einspielen (Server vorher stoppen)
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Zeitzonen fest einbauen: das Laufzeit-Image braucht kein tzdata-Paket

	"forge.gpl-nas.de/physiobase/internal/config"
	"forge.gpl-nas.de/physiobase/internal/database"
	"forge.gpl-nas.de/physiobase/internal/feed"
	"forge.gpl-nas.de/physiobase/internal/logsafe"
	"forge.gpl-nas.de/physiobase/internal/site"
	"forge.gpl-nas.de/physiobase/internal/store"
	"forge.gpl-nas.de/physiobase/internal/version"
	"forge.gpl-nas.de/physiobase/internal/web"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			os.Exit(printVersion(os.Args[2:]))
		case "hash-password":
			os.Exit(hashPassword())
		case "healthcheck":
			os.Exit(healthcheck())
		case "seed-assessments":
			os.Exit(seedAssessments())
		case "restore-check":
			os.Exit(restoreCheck(os.Args[2:]))
		case "restore":
			os.Exit(restoreOffline(os.Args[2:]))
		default:
			fmt.Fprintf(os.Stderr, "unbekannter Befehl %q (version, hash-password, healthcheck, seed-assessments, restore-check, restore)\n", logsafe.Value(os.Args[1]))
			os.Exit(2)
		}
	}
	if err := run(); err != nil {
		// Konfigurationsfehler enthalten Umgebungsvariablen; Steuerzeichen würden
		// sonst die Log-Zeile sprengen (log injection).
		slog.Error("beendet mit fehler", "err", logsafe.Value(err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var h slog.Handler = slog.NewTextHandler(os.Stderr, opts)
	if cfg.LogJSON {
		h = slog.NewJSONHandler(os.Stderr, opts)
	}
	log := slog.New(h)
	slog.SetDefault(log)

	for _, dir := range []string{cfg.MediaDir, cfg.DocsDir} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("ordner %s: %w", dir, err)
		}
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := database.Close(db); err != nil {
			log.Error("datenbank schließen", "err", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go database.RunBackups(ctx, db, cfg.BackupDir, cfg.BackupKeep, log)

	st := store.New(db)
	go feed.Run(ctx, st, log)
	if n, err := st.NormalizeDobs(ctx, time.Now()); err != nil {
		return fmt.Errorf("geburtsdaten normalisieren: %w", err)
	} else if n > 0 {
		log.Info("geburtsdaten normalisiert", "patienten", n)
	}
	if cfg.Seed {
		if seeded, err := st.Seed(ctx); err != nil {
			return fmt.Errorf("beispieldaten: %w", err)
		} else if seeded {
			log.Info("beispieleinträge angelegt")
			if n, err := st.SeedAssessments(ctx); err != nil {
				return fmt.Errorf("assessments: %w", err)
			} else if n > 0 {
				log.Info("assessments angelegt", "anzahl", n)
			}
		}
	}
	if cfg.Demo {
		seeded, err := st.SeedDemoOnce(ctx)
		if err != nil {
			return fmt.Errorf("demo-daten: %w", err)
		}
		if seeded {
			log.Info("demo-patienten angelegt")
		}
	}
	srv, err := web.New(ctx, cfg, st, log)
	if err != nil {
		return err
	}

	go srv.RunTariffChecks(ctx)
	httpSrv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	servers := []*http.Server{httpSrv}
	if cfg.SitePort != 0 {
		siteName, _ := st.Setting(ctx, "text.practice_name")
		if strings.TrimSpace(siteName) == "" {
			siteName = cfg.PracticeName
		}
		opts := site.Options{
			SiteURL: cfg.SiteURL, SiteName: siteName, StatsEnabled: cfg.SiteStats,
			SMTP: cfg.SMTP, Demo: cfg.Demo,
			SecureCookies: strings.HasPrefix(cfg.SiteURL, "https://") || strings.HasPrefix(cfg.BaseURL, "https://"),
		}
		servers = append(servers, &http.Server{Addr: fmt.Sprintf(":%d", cfg.SitePort), Handler: site.Handler(st, opts), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second})
	}
	// Bind both before serving: a misconfigured site port must not leave half a service.
	var listeners []net.Listener
	for _, sv := range servers {
		ln, err := net.Listen("tcp", sv.Addr)
		if err != nil {
			for _, l := range listeners {
				_ = l.Close()
			}
			return err
		}
		listeners = append(listeners, ln)
	}
	errCh := make(chan error, len(servers))
	for i, sv := range servers {
		go func() { errCh <- sv.Serve(listeners[i]) }()
	}
	log.Info("physiobase gestartet", "port", cfg.Port, "website_port", cfg.SitePort)
	select {
	case err = <-errCh:
	case <-ctx.Done():
	}
	stop()
	shutCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, sv := range servers {
		if shutdownErr := sv.Shutdown(shutCtx); shutdownErr != nil {
			_ = sv.Close()
			err = errors.Join(err, shutdownErr)
		}
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// seedAssessments trägt die mitgelieferten Assessments in eine bestehende
// Installation nach. Mehrfaches Aufrufen ist harmlos.
func seedAssessments() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := database.Close(db); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	n, err := store.New(db).SeedAssessments(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("%d Assessments angelegt\n", n)
	return 0
}

func hashPassword() int {
	fmt.Fprint(os.Stderr, "Passwort: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(os.Stderr, "kein Passwort gelesen")
		return 1
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 8 {
		fmt.Fprintln(os.Stderr, "Passwort zu kurz (mind. 8 Zeichen)")
		return 1
	}
	h, err := web.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(h)
	return 0
}

func healthcheck() int {
	port := os.Getenv("PHYSIOBASE_PORT")
	if port == "" {
		port = "8080"
	}
	c := http.Client{Timeout: 4 * time.Second}
	if _, err := strconv.Atoi(port); err != nil {
		return 1
	}
	// Fester Loopback-Aufruf, Port ist numerisch geprüft.
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz") //nolint:gosec // G704: kein fremdes Ziel möglich
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func printVersion(args []string) int {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		_ = enc.Encode(map[string]string{
			"version":    version.Version,
			"commit":     version.Commit,
			"build_info": version.BuildInfo(),
		})
		return 0
	}
	fmt.Printf("PhysioBase %s (%s)\n", version.Version, version.Commit)
	return 0
}

func restoreCheck(args []string) int {
	var file string
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
			continue
		}
		if file == "" {
			file = a
		}
	}
	if file == "" {
		fmt.Fprintln(os.Stderr, "Verwendung: physiobase restore-check <backup.db> [--json]")
		return 2
	}
	rep, err := database.RestoreDrill(context.Background(), file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Wiederherstellungs-Test fehlgeschlagen: %v\n", err)
		return 1
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"app_version": version.Version,
			"app_commit":  version.Commit,
			"report":      rep,
		})
		return 0
	}
	fmt.Printf("Wiederherstellungs-Test OK: %s\n", rep.File)
	fmt.Printf("  SHA-256:       %s\n", rep.SHA256)
	fmt.Printf("  Schema:        %d\n", rep.SchemaVersion)
	fmt.Printf("  Integrität:    ok | Fremdschlüssel: ok | Dauer: %d ms\n", rep.DurationMs)
	fmt.Printf("  Datensätze:    Benutzer=%d Patienten=%d Befunde=%d Verlauf=%d Verordnungen=%d Termine=%d Audit=%d\n",
		rep.Counts["users"], rep.Counts["patients"], rep.Counts["befunde"], rep.Counts["sessions"],
		rep.Counts["prescriptions"], rep.Counts["appointments"], rep.Counts["audit_log"])
	return 0
}

func restoreOffline(args []string) int {
	if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
		fmt.Fprintln(os.Stderr, "Verwendung: physiobase restore <backup.db>  (Server vorher stoppen!)")
		return 2
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	pre, rep, err := database.RestoreFromBackup(context.Background(), args[0], cfg.DBPath, cfg.BackupDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Wiederherstellung fehlgeschlagen: %v\n", err)
		return 1
	}
	fmt.Printf("Datenbank erfolgreich wiederhergestellt nach %s (Schema %d, SHA-256 %s)\n", cfg.DBPath, rep.SchemaVersion, rep.SHA256)
	if pre != "" {
		fmt.Printf("Vorherige Datenbank gesichert unter: %s\n", pre)
	}
	return 0
}
