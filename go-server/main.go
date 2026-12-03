package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"ndege/internal/auth"
	"ndege/internal/config"
	"ndege/internal/database"
	"ndege/internal/game"
	"ndege/internal/handlers"
	"ndege/internal/jobs"
	"ndege/internal/ws"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func main() {
	cfg := config.Load()
	if cfg.Env == "production" && (cfg.JWTSecret == "ndege-dev-secret-change-me-in-production" || len(cfg.JWTSecret) < 32) {
		panic("JWT_SECRET must be set to a strong (>=32 char) value in production")
	}
	startedAt := time.Now()

	db, err := database.Connect(cfg)
	if err != nil {
		panic("failed to connect to database: " + err.Error())
	}
	if err := database.Migrate(db); err != nil {
		panic("failed to run database migrations: " + err.Error())
	}

	hub := ws.NewHub()
	hub.Upgrader.CheckOrigin = func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		if origin == cfg.ClientURL {
			return true
		}
		if u, err := url.Parse(origin); err == nil && u.Host != "" && u.Host == r.Host {
			return true
		}
		return false
	}
	go hub.Run()
	go jobs.RunReconciler(db, cfg, 5*time.Minute)

	engine := game.New(db, hub, cfg)

	hub.OnAuth = func(client *ws.Client, token string) {
		claims, err := auth.ParseToken(token, cfg.JWTSecret)
		if err != nil || client == nil {
			hub.Send(client, "game:autherror", "Session expired. Please log in again.")
			return
		}
		if auth.IsBlacklisted(db, token) || auth.IsSessionInvalidated(db, claims) {
			hub.Send(client, "game:autherror", "Session ended. Please log in again.")
			return
		}
		var userID int64
		var username string
		if err := db.QueryRow("SELECT id, username FROM users WHERE id = $1", claims.Subject).Scan(&userID, &username); err != nil {
			hub.Send(client, "game:autherror", "Account not found. Please log in again.")
			return
		}
		client.SetUser(userID, username)
		client.SetToken(token)
		hub.Join(userID, client)
		hub.Send(client, "game:authenticated", gin.H{"username": username, "activeBet": engine.GetActiveBet(userID)})
	}

	hub.OnCashout = func(client *ws.Client, betID int64) {
		if client.UserID() <= 0 {
			hub.Send(client, "game:error", "Please log in to cash out.")
			return
		}
		token := client.Token()
		claims, err := auth.ParseToken(token, cfg.JWTSecret)
		if err != nil || auth.IsBlacklisted(db, token) || auth.IsSessionInvalidated(db, claims) {
			hub.Send(client, "game:error", "Session ended. Please log in again.")
			return
		}
		if _, _, err := engine.CashOut(client.UserID(), betID); err != nil {
			hub.Send(client, "game:error", err.Error())
		}
	}

	hub.OnRequest = func(client *ws.Client) {
		if client.UserID() > 0 {
			hub.Send(client, "game:authenticated", gin.H{
				"username":  client.Username(),
				"activeBet": engine.GetActiveBet(client.UserID()),
			})
		}
		hub.Send(client, "game:state", engine.PublicState())
	}

	if err := engine.Start(); err != nil {
		panic("failed to start game engine: " + err.Error())
	}

	handler := handlers.New(cfg, engine)

	r := gin.Default()

	// CORS middleware
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.ClientURL},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	// Security headers
	r.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		if cfg.CookieSecure {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'self';")
		c.Next()
	})

	// Limit request body size
	r.Use(func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		c.Next()
	})

	// Per-IP rate limiting middleware
	type clientRateLimiter struct {
		mu       sync.Mutex
		limiters map[string]*rate.Limiter
	}
	rl := &clientRateLimiter{limiters: make(map[string]*rate.Limiter)}
	r.Use(func(c *gin.Context) {
		ip := c.ClientIP()
		rl.mu.Lock()
		if _, ok := rl.limiters[ip]; !ok {
			rl.limiters[ip] = rate.NewLimiter(rate.Limit(10), 20)
		}
		rl.mu.Unlock()
		if !rl.limiters[ip].Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			c.Abort()
			return
		}
		c.Next()
	})

	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "uptime": time.Since(startedAt).Seconds(), "time": time.Now().Format("2006-01-02T15:04:05Z07:00")})
	})

	r.POST("/api/auth/register", handler.Register)
	r.POST("/api/auth/login", handler.Login)
	r.POST("/api/auth/otp/send", handler.SendOTP)
	r.POST("/api/auth/otp/verify", handler.VerifyOTP)
	r.GET("/api/auth/me", auth.Middleware(db, cfg.JWTSecret), handler.Me)
	r.POST("/api/auth/logout", auth.Middleware(db, cfg.JWTSecret), handler.Logout)
	r.POST("/api/auth/change-password", auth.Middleware(db, cfg.JWTSecret), handler.ChangePassword)

	r.GET("/api/account/profile", auth.Middleware(db, cfg.JWTSecret), handler.GetProfile)
	r.PUT("/api/account/profile", auth.Middleware(db, cfg.JWTSecret), handler.UpdateProfile)
	r.POST("/api/account/deposit", auth.Middleware(db, cfg.JWTSecret), handler.Deposit)
	r.POST("/api/account/withdraw", auth.Middleware(db, cfg.JWTSecret), handler.Withdraw)
	r.GET("/api/account/transactions", auth.Middleware(db, cfg.JWTSecret), handler.Transactions)
	r.GET("/api/account/bets", auth.Middleware(db, cfg.JWTSecret), handler.Bets)
	r.GET("/api/account/stats", auth.Middleware(db, cfg.JWTSecret), handler.Stats)
	r.POST("/api/account/change-password", auth.Middleware(db, cfg.JWTSecret), handler.ChangePassword)
	r.POST("/api/account/logout-all", auth.Middleware(db, cfg.JWTSecret), handler.LogoutAll)

	r.GET("/api/game/names", handler.UserNames)
	r.GET("/api/game/state", handler.GameState)
	r.GET("/api/game/history", handler.GameHistory)
	r.GET("/api/game/recent-winners", handler.RecentWinners)
	r.GET("/api/game/leaderboard", handler.Leaderboard)
	r.POST("/api/game/bet", auth.Middleware(db, cfg.JWTSecret), handler.PlaceBet)
	r.POST("/api/payments/mpesa/stkpush", auth.Middleware(db, cfg.JWTSecret), handler.MpesaSTKPush)
	r.GET("/api/payments/mpesa/status/:checkoutId", auth.Middleware(db, cfg.JWTSecret), handler.MpesaStatus)
	r.POST("/api/payments/mpesa/callback", handler.MpesaCallback)
	r.POST("/api/payments/mpesa/b2c", auth.Middleware(db, cfg.JWTSecret), handler.MpesaB2CWithdraw)
	r.POST("/api/payments/mpesa/b2c/result", handler.MpesaB2CResult)
	r.POST("/api/payments/mpesa/b2c/timeout", handler.MpesaB2CTimeout)
	r.POST("/api/game/cashout", auth.Middleware(db, cfg.JWTSecret), handler.CashOut)
	r.GET("/api/game/active-bet", auth.Middleware(db, cfg.JWTSecret), handler.ActiveBet)
	r.GET("/api/game/stats", auth.Middleware(db, cfg.JWTSecret), handler.GameStats)

	r.GET("/ws", hub.Serve)

	clientDist := "../client/dist"
	r.Static("/assets", clientDist+"/assets")
	r.GET("/", func(c *gin.Context) { c.File(clientDist + "/index.html") })
	r.NoRoute(func(c *gin.Context) { c.File(clientDist + "/index.html") })

	gin.SetMode(gin.ReleaseMode)
	port := cfg.Port
	if port == "" {
		port = "4000"
	}

	server := &http.Server{Addr: ":" + port, Handler: r}

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-stop
		fmt.Println("shutting down server...")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			fmt.Println("server forced to shutdown:", err)
		}
	}()

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		panic(err.Error())
	}
}
