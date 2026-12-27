package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	familypostgres "github.com/Keita-0025/fuwastudy/apps/api/internal/family/postgres"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/httpapi"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
	pdcapostgres "github.com/Keita-0025/fuwastudy/apps/api/internal/pdca/postgres"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
	rewardpostgres "github.com/Keita-0025/fuwastudy/apps/api/internal/reward/postgres"
)

func main() {
	ctx := context.Background()
	cfg := platform.LoadConfig()
	clock := platform.RealClock{}
	rng := platform.CryptoRandom{}

	repo, err := curriculum.LoadFromDir(cfg.ContentDir)
	if err != nil {
		log.Fatalf("load curriculum from %s: %v", cfg.ContentDir, err)
	}
	if errs := curriculum.Validate(repo); len(errs) > 0 {
		log.Fatalf("curriculum validation failed: %v", errs[0])
	}

	storage, err := platform.NewStorage(cfg, clock)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}
	notifier := platform.NewNotifier(cfg)

	pool, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	if pool != nil {
		defer pool.Close()
	}

	var (
		pdcaStore   pdca.Store
		rewardStore reward.Store
		familyStore family.Store
		dbMode      string
	)
	if pool != nil {
		pdcaStore = pdcapostgres.NewStore(pool)
		rewardStore = rewardpostgres.NewStore(pool)
		familyStore = familypostgres.NewStore(pool)
		dbMode = "postgres"
	} else {
		pdcaStore = pdca.NewMemoryStore()
		rewardStore = reward.NewMemoryStore()
		familyStore = family.NewMemoryStore()
		dbMode = "memory"
	}

	pdcaEngine := pdca.NewEngine(repo, pdcaStore, clock, rng)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, rewardStore, pdcaEngine, clock, rng)
	authSvc := family.NewAuthService(familyStore, clock, rng, cfg.DevMode)
	reportSvc := family.NewReportService(familyStore, analyticsSvc, notifier, storage, clock, rng, cfg.PublicBaseURL)

	var oidcVerifier platform.OIDCVerifier
	if cfg.CloudSchedulerAudience != "" && cfg.CloudSchedulerServiceAccount != "" {
		oidcVerifier = platform.NewGoogleOIDCVerifier(cfg.CloudSchedulerAudience, cfg.CloudSchedulerServiceAccount, clock)
	}

	bootstrapFamilyAndSeed(ctx, cfg, clock, rng, storage, pdcaEngine, authSvc)

	srv := httpapi.NewServer(httpapi.Dependencies{
		Config:       cfg,
		Clock:        clock,
		DBMode:       dbMode,
		Storage:      storage,
		Notifier:     notifier,
		OIDCVerifier: oidcVerifier,
		Curriculum:   repo,
		PDCA:         pdcaEngine,
		Analytics:    analyticsSvc,
		Reward:       rewardSvc,
		Auth:         authSvc,
		FamilyReport: reportSvc,
	})

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("FuwaStudy API listening on :%s (db=%s storage=%s line=%s dev=%v)",
			cfg.Port, dbMode, storage.Mode(), notifier.Mode(), cfg.DevMode)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func bootstrapFamilyAndSeed(
	ctx context.Context,
	cfg platform.Config,
	clock platform.Clock,
	rng platform.CryptoRandom,
	storage platform.Storage,
	pdcaEngine *pdca.Engine,
	authSvc *family.AuthService,
) {
	email := cfg.BootstrapEmail
	password := cfg.BootstrapPassword
	pin := cfg.BootstrapParentPIN

	if cfg.DevMode {
		if email == "" {
			email = "family@fuwastudy.local"
		}
		if password == "" {
			password = rng.Hex(12)
			log.Printf("[DEV] generated temporary family password for %s (set BOOTSTRAP_FAMILY_PASSWORD to override)", email)
		}
		if pin == "" {
			pin = rng.Digits(4)
			log.Printf("[DEV] generated temporary parent PIN=%s (set BOOTSTRAP_PARENT_PIN to override)", pin)
		}
	}

	if email == "" || password == "" || pin == "" {
		return
	}

	acc, err := authSvc.BootstrapAccount(ctx, email, password, pin, cfg.BootstrapChildName)
	if err != nil {
		log.Printf("bootstrap account skipped: %v", err)
		return
	}
	if !cfg.DevMode {
		return
	}

	existing, _ := pdcaEngine.ListAttempts(ctx, acc.ChildID)
	if len(existing) > 0 {
		return
	}

	seedSampleProgress(ctx, acc.ChildID, clock.Now(), storage, pdcaEngine)
}

func seedSampleProgress(ctx context.Context, childID string, now time.Time, storage platform.Storage, engine *pdca.Engine) {
	yesterday := now.Add(-26 * time.Hour)
	samplePNG := renderSampleHiraganaPNG()
	hwURL, _ := storage.Put(ctx, "handwriting/"+childID+"/seed_a.png", "image/png", samplePNG)

	_ = engine.SaveHandwriting(ctx, pdca.HandwritingRecord{
		ID:         "hw_seed_a",
		ChildID:    childID,
		SkillID:    "jp_hira_あ",
		TargetChar: "あ",
		GuideMode:  "blank",
		Score:      94,
		Passed:     true,
		ImageURL:   hwURL,
		CreatedAt:  now.Add(-2 * time.Hour),
	})

	attempts := []pdca.AttemptInput{
		{ClientEventID: "seed_1", SessionID: "seed", QuestionID: "q_jp_hira_あ_listen", SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "crown_test", SelectedID: "opt_あ", ExpectedID: "opt_あ", IsCorrect: true, ResponseMs: 1650, AnsweredAt: yesterday},
		{ClientEventID: "seed_2", SessionID: "seed", QuestionID: "q_jp_hira_あ_listen", SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "surprise_mastery", SelectedID: "opt_あ", ExpectedID: "opt_あ", IsCorrect: true, ResponseMs: 1480, AnsweredAt: now.Add(-3 * time.Hour)},
		{ClientEventID: "seed_3", SessionID: "seed", QuestionID: "q_jp_hira_い_listen", SkillID: "jp_hira_い", SubjectID: "japanese", Mode: "crown_test", SelectedID: "opt_い", ExpectedID: "opt_い", IsCorrect: true, ResponseMs: 1800, AnsweredAt: yesterday},
		{ClientEventID: "seed_4", SessionID: "seed", QuestionID: "q_jp_hira_い_listen", SkillID: "jp_hira_い", SubjectID: "japanese", Mode: "surprise_mastery", SelectedID: "opt_い", ExpectedID: "opt_い", IsCorrect: true, ResponseMs: 1720, AnsweredAt: now.Add(-2 * time.Hour)},
		{ClientEventID: "seed_5", SessionID: "seed", QuestionID: "q_jp_hira_う_listen", SkillID: "jp_hira_う", SubjectID: "japanese", Mode: "practice", SelectedID: "opt_う", ExpectedID: "opt_う", IsCorrect: true, ResponseMs: 2100, AnsweredAt: now.Add(-90 * time.Minute)},
		{ClientEventID: "seed_6", SessionID: "seed", QuestionID: "q_jp_hira_ぬ_listen", SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test", SelectedID: "opt_d0_め", ExpectedID: "opt_ぬ", IsCorrect: false, ResponseMs: 4200, AnsweredAt: now.Add(-80 * time.Minute)},
		{ClientEventID: "seed_7", SessionID: "seed", QuestionID: "q_jp_hira_ぬ_listen", SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "revenge", SelectedID: "opt_ぬ", ExpectedID: "opt_ぬ", IsCorrect: true, ResponseMs: 2600, DiscoveryCompleted: true, AnsweredAt: now.Add(-70 * time.Minute)},
		{ClientEventID: "seed_8", SessionID: "seed", QuestionID: "q_en_alpha_B_phonics", SkillID: "en_alpha_B", SubjectID: "english", Mode: "crown_test", SelectedID: "opt_d0_D", ExpectedID: "opt_B", IsCorrect: false, ResponseMs: 3900, AnsweredAt: now.Add(-60 * time.Minute)},
		{ClientEventID: "seed_9", SessionID: "seed", QuestionID: "q_math_add_1_2", SkillID: "math_add_1_2", SubjectID: "math", Mode: "crown_test", SelectedID: "opt_3", ExpectedID: "opt_3", IsCorrect: true, ResponseMs: 1750, DifficultyTag: "sum_le_5", AnsweredAt: now.Add(-50 * time.Minute)},
		{ClientEventID: "seed_10", SessionID: "seed", QuestionID: "q_math_add_2_3", SkillID: "math_add_2_3", SubjectID: "math", Mode: "crown_test", SelectedID: "opt_5", ExpectedID: "opt_5", IsCorrect: true, ResponseMs: 1850, DifficultyTag: "sum_le_5", AnsweredAt: now.Add(-45 * time.Minute)},
		{ClientEventID: "seed_11", SessionID: "seed", QuestionID: "q_math_add_4_3", SkillID: "math_add_4_3", SubjectID: "math", Mode: "crown_test", SelectedID: "opt_7", ExpectedID: "opt_7", IsCorrect: true, ResponseMs: 8400, DifficultyTag: "sum_ge_6", AnsweredAt: now.Add(-40 * time.Minute)},
		{ClientEventID: "seed_12", SessionID: "seed", QuestionID: "q_math_add_7_5", SkillID: "math_add_7_5", SubjectID: "math", Mode: "crown_test", SelectedID: "opt_12", ExpectedID: "opt_12", IsCorrect: true, ResponseMs: 9200, DifficultyTag: "sum_ge_6", AnsweredAt: now.Add(-35 * time.Minute)},
		{ClientEventID: "seed_13", SessionID: "seed", QuestionID: "q_read_dog_meat", SkillID: "read_dog_meat", SubjectID: "reading", Mode: "practice", SelectedID: "opt_いぬが にくを たべている", ExpectedID: "opt_いぬが にくを たべている", IsCorrect: true, ResponseMs: 3400, AnsweredAt: now.Add(-20 * time.Minute)},
		{ClientEventID: "seed_14", SessionID: "seed", QuestionID: "q_think_clock_why_room", SkillID: "think_clock_why_room", SubjectID: "thinking", Mode: "practice", SelectedID: "opt_まだ 4の せんに ついていないから", ExpectedID: "opt_まだ 4の せんに ついていないから", IsCorrect: true, ResponseMs: 4100, AnsweredAt: now.Add(-15 * time.Minute)},
	}
	_, _, _ = engine.RecordBatch(ctx, childID, attempts)
}

func renderSampleHiraganaPNG() []byte {
	const size = 240
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{R: 255, G: 248, B: 252, A: 255}
	grid := color.RGBA{R: 245, G: 210, B: 229, A: 255}
	ink := color.RGBA{R: 244, G: 84, B: 158, A: 255}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, bg)
		}
	}
	for i := 16; i < size-16; i += 2 {
		if (i/6)%2 == 0 {
			img.Set(size/2, i, grid)
			img.Set(i, size/2, grid)
		}
	}

	drawThickLine(img, 54, 66, 184, 62, 7, ink)
	drawThickLine(img, 116, 36, 112, 198, 7, ink)
	for deg := 0; deg <= 290; deg += 4 {
		rad := float64(deg) * math.Pi / 180
		cx := 124.0 + 44.0*math.Cos(rad)
		cy := 146.0 + 38.0*math.Sin(rad)
		drawDot(img, int(cx), int(cy), 7, ink)
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func drawThickLine(img *image.RGBA, x0, y0, x1, y1, radius int, c color.RGBA) {
	steps := max(abs(x1-x0), abs(y1-y0))
	if steps == 0 {
		drawDot(img, x0, y0, radius, c)
		return
	}
	for i := 0; i <= steps; i++ {
		x := x0 + (x1-x0)*i/steps
		y := y0 + (y1-y0)*i/steps
		drawDot(img, x, y, radius, c)
	}
}

func drawDot(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	b := img.Bounds()
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r*r {
				x, y := cx+dx, cy+dy
				if x >= b.Min.X && x < b.Max.X && y >= b.Min.Y && y < b.Max.Y {
					img.Set(x, y, c)
				}
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
