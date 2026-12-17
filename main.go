package main

import (
	"log"
	"net/http"
	"os"

	"lms-arya-backend/internal/config"
	"lms-arya-backend/internal/handlers"
	"lms-arya-backend/internal/middleware"
	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/seed"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	db, err := config.InitDB(cfg)
	if err != nil {
		log.Fatalf("database initialization failed: %v", err)
	}

	if err := seed.SeedDefaultAdmin(db); err != nil {
		log.Fatalf("default admin seed failed: %v", err)
	}
	if err := seed.SeedDemoData(db); err != nil {
		log.Fatalf("demo data seed failed: %v", err)
	}

	r := gin.Default()
	r.Use(middleware.CORS(cfg.CORSOrigin))

	_ = os.MkdirAll("uploads", 0755)
	r.Static("/uploads", "./uploads")

	api := r.Group("/api")
	api.GET("/health", func(c *gin.Context) {
		utils.Success(c, http.StatusOK, "LMS Go API is running", gin.H{
			"status": "ok",
		})
	})

	// Auth routes
	authHandler := handlers.NewAuthHandler(db, cfg)
	auth := api.Group("/auth")
	{
		auth.POST("/login", authHandler.Login)
		auth.POST("/refresh", authHandler.Refresh)
		auth.GET("/me", middleware.AuthRequired(cfg.JWTSecret), authHandler.Me)
	}

	// Admin routes (JWT + RoleAdmin required)
	adminHandler := handlers.NewAdminHandler(db)
	admin := api.Group("/admin")
	admin.Use(middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRoles(models.RoleAdmin))
	{
		// Users
		admin.GET("/users", adminHandler.ListUsers)
		admin.GET("/users/import-template", adminHandler.DownloadUserImportTemplate)
		admin.POST("/users/import", adminHandler.ImportUsers)
		admin.POST("/users", adminHandler.CreateUser)
		admin.PUT("/users/:id", adminHandler.UpdateUser)
		admin.PATCH("/users/:id/status", adminHandler.ToggleUserStatus)
		admin.PATCH("/users/:id/reset-password", adminHandler.ResetUserPassword)
		admin.DELETE("/users/:id", adminHandler.DeleteUser)

		// Majors (Jurusan)
		admin.GET("/majors", adminHandler.ListMajors)
		admin.POST("/majors", adminHandler.CreateMajor)
		admin.PUT("/majors/:id", adminHandler.UpdateMajor)
		admin.DELETE("/majors/:id", adminHandler.DeleteMajor)

		// Classes (Kelas)
		admin.GET("/classes", adminHandler.ListClasses)
		admin.GET("/classes/:id/students", adminHandler.ListClassStudents)
		admin.POST("/classes", adminHandler.CreateClass)
		admin.PUT("/classes/:id", adminHandler.UpdateClass)
		admin.DELETE("/classes/:id", adminHandler.DeleteClass)

		// Subjects (Mapel)
		admin.GET("/subjects", adminHandler.ListSubjects)
		admin.POST("/subjects", adminHandler.CreateSubject)
		admin.PUT("/subjects/:id", adminHandler.UpdateSubject)
		admin.DELETE("/subjects/:id", adminHandler.DeleteSubject)

		// Teaching Assignments (Class-Subject)
		admin.GET("/assignments", adminHandler.ListAssignments)
		admin.POST("/assignments", adminHandler.CreateAssignment)
		admin.PUT("/assignments/:id", adminHandler.UpdateAssignment)
		admin.DELETE("/assignments/:id", adminHandler.DeleteAssignment)
	}

	// Guru routes (JWT + RoleGuru required)
	guruHandler := handlers.NewGuruHandler(db)
	guru := api.Group("/guru")
	guru.Use(middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRoles(models.RoleGuru))
	{
		guru.GET("/overview", guruHandler.GetOverview)
		guru.GET("/assignments", guruHandler.ListMyAssignments)
		guru.POST("/upload", guruHandler.UploadFile)

		guru.GET("/materials", guruHandler.ListMaterials)
		guru.POST("/materials", guruHandler.CreateMaterial)
		guru.PUT("/materials/:id", guruHandler.UpdateMaterial)
		guru.DELETE("/materials/:id", guruHandler.DeleteMaterial)

		guru.GET("/assessments", guruHandler.ListAssessments)
		guru.POST("/assessments", guruHandler.CreateAssessment)
		guru.PUT("/assessments/:id", guruHandler.UpdateAssessment)
		guru.DELETE("/assessments/:id", guruHandler.DeleteAssessment)

		guru.GET("/assessments/:id/submissions", guruHandler.ListAssessmentSubmissions)
		guru.PATCH("/submissions/:id/grade", guruHandler.GradeSubmission)
	}

	// Siswa routes (JWT + RoleSiswa required)
	siswaHandler := handlers.NewSiswaHandler(db)
	siswa := api.Group("/siswa")
	siswa.Use(middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRoles(models.RoleSiswa))
	{
		siswa.GET("/courses", siswaHandler.ListCourses)
		siswa.GET("/materials", siswaHandler.ListMaterials)
		siswa.POST("/upload", siswaHandler.UploadFile)
		siswa.GET("/assessments", siswaHandler.ListAssessments)
		siswa.POST("/assessments/:id/submit", siswaHandler.SubmitAssessment)
		siswa.GET("/grades", siswaHandler.ListGrades)
	}

	// Monitoring & Reports routes (Kurikulum & Kepsek)
	monitoringHandler := handlers.NewMonitoringHandler(db)
	monitoring := api.Group("/monitoring")
	monitoring.Use(
		middleware.AuthRequired(cfg.JWTSecret),
		middleware.RequireRoles(models.RoleKurikulum, models.RoleKepsek),
	)
	{
		monitoring.GET("/filters", monitoringHandler.GetFilters)
		monitoring.GET("/overview", monitoringHandler.GetOverview)
		monitoring.GET("/teachers", monitoringHandler.ListTeachers)
		monitoring.GET("/grades", monitoringHandler.ListGrades)
	}

	reports := api.Group("/reports")
	reports.Use(
		middleware.AuthRequired(cfg.JWTSecret),
		middleware.RequireRoles(models.RoleKurikulum, models.RoleKepsek),
	)
	{
		reports.GET("/export", monitoringHandler.ExportAcademicReport)
	}

	log.Printf("Server listening on :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
