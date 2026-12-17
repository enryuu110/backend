package seed

import (
	"encoding/json"
	"log"

	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"gorm.io/gorm"
)

// SeedDefaultAdmin creates the initial admin account if it does not already exist.
func SeedDefaultAdmin(db *gorm.DB) error {
	_, err := ensureUser(db, "Administrator", "admin@lms.sch.id", "admin123", models.RoleAdmin)
	return err
}

// SeedDemoData idempotently populates demo accounts for all 5 roles, majors,
// classes, subjects, a teaching assignment, and sample material & quiz.
func SeedDemoData(db *gorm.DB) error {
	// 1. Majors
	rpl := models.Major{Code: "RPL", Name: "Rekayasa Perangkat Lunak", Description: "Kompetensi keahlian pengembangan perangkat lunak"}
	if err := db.Where("code = ?", rpl.Code).FirstOrCreate(&rpl).Error; err != nil {
		return err
	}
	tkj := models.Major{Code: "TKJ", Name: "Teknik Komputer dan Jaringan", Description: "Kompetensi keahlian jaringan komputer"}
	if err := db.Where("code = ?", tkj.Code).FirstOrCreate(&tkj).Error; err != nil {
		return err
	}

	// 2. Classes
	xiRpl1 := models.Class{
		Name:         "XI RPL 1",
		GradeLevel:   "11",
		MajorID:      rpl.ID,
		AcademicYear: "2026/2027",
	}
	if err := db.Where("name = ? AND academic_year = ?", xiRpl1.Name, xiRpl1.AcademicYear).FirstOrCreate(&xiRpl1).Error; err != nil {
		return err
	}
	xiTkj1 := models.Class{
		Name:         "XI TKJ 1",
		GradeLevel:   "11",
		MajorID:      tkj.ID,
		AcademicYear: "2026/2027",
	}
	if err := db.Where("name = ? AND academic_year = ?", xiTkj1.Name, xiTkj1.AcademicYear).FirstOrCreate(&xiTkj1).Error; err != nil {
		return err
	}

	// 3. Subjects
	pweb := models.Subject{Code: "PWEB", Name: "Pemrograman Web", Description: "HTML, CSS, JavaScript, dan Web API"}
	if err := db.Where("code = ?", pweb.Code).FirstOrCreate(&pweb).Error; err != nil {
		return err
	}
	mtk := models.Subject{Code: "MTK", Name: "Matematika Wajib", Description: "Aljabar, Geometri, dan Statistika"}
	if err := db.Where("code = ?", mtk.Code).FirstOrCreate(&mtk).Error; err != nil {
		return err
	}

	// 4. Demo Users (Guru, Siswa, Kurikulum, Kepsek)
	guru, err := ensureUser(db, "Budi Santoso, S.Kom", "guru@lms.sch.id", "guru123", models.RoleGuru)
	if err != nil {
		return err
	}
	nipVal := "DEMO-GURU-001"
	var nipUsed int64
	db.Model(&models.GuruProfile{}).Where("n_ip = ?", nipVal).Count(&nipUsed)
	var nipPtr *string
	if nipUsed == 0 {
		nipPtr = &nipVal
	}
	guruProfile := models.GuruProfile{
		UserID:         guru.ID,
		NIP:            nipPtr,
		Phone:          "081234567890",
		Specialization: "Pemrograman Web",
	}
	if err := db.Where("user_id = ?", guru.ID).FirstOrCreate(&guruProfile).Error; err != nil {
		return err
	}

	if xiRpl1.HomeroomTeacherID == nil {
		xiRpl1.HomeroomTeacherID = &guru.ID
		_ = db.Save(&xiRpl1).Error
	}

	siswa, err := ensureUser(db, "Andi Pratama", "siswa@lms.sch.id", "siswa123", models.RoleSiswa)
	if err != nil {
		return err
	}
	nisnVal := "DEMO-SISWA-001"
	var nisnUsed int64
	db.Model(&models.SiswaProfile{}).Where("nisn = ?", nisnVal).Count(&nisnUsed)
	var nisnPtr *string
	if nisnUsed == 0 {
		nisnPtr = &nisnVal
	}
	siswaProfile := models.SiswaProfile{
		UserID:      siswa.ID,
		NISN:        nisnPtr,
		ClassID:     &xiRpl1.ID,
		Phone:       "081234567891",
		ParentPhone: "081234567892",
	}
	if err := db.Where("user_id = ?", siswa.ID).FirstOrCreate(&siswaProfile).Error; err != nil {
		return err
	}

	if _, err := ensureUser(db, "Siti Aminah, M.Pd", "kurikulum@lms.sch.id", "kurikulum123", models.RoleKurikulum); err != nil {
		return err
	}
	if _, err := ensureUser(db, "Drs. Hendra Wijaya", "kepsek@lms.sch.id", "kepsek123", models.RoleKepsek); err != nil {
		return err
	}

	// 5. Teaching Assignment
	ta := models.TeachingAssignment{
		TeacherID:    guru.ID,
		ClassID:      xiRpl1.ID,
		SubjectID:    pweb.ID,
		AcademicYear: "2026/2027",
		Semester:     "ganjil",
	}
	if err := db.Where(
		"teacher_id = ? AND class_id = ? AND subject_id = ? AND academic_year = ? AND semester = ?",
		ta.TeacherID, ta.ClassID, ta.SubjectID, ta.AcademicYear, ta.Semester,
	).FirstOrCreate(&ta).Error; err != nil {
		return err
	}

	// 6. Sample Material
	mat := models.Material{
		AssignmentID: ta.ID,
		Title:        "Bab 1: Pengenalan HTML, CSS & Arsitektur Web",
		Content:      "Pelajari struktur dasar dokumen HTML5, styling dengan CSS, serta cara kerja request/response HTTP antara browser dan server.",
		IsPublished:  true,
		CreatedBy:    guru.ID,
	}
	if err := db.Where("assignment_id = ? AND title = ?", mat.AssignmentID, mat.Title).FirstOrCreate(&mat).Error; err != nil {
		return err
	}

	// 7. Sample Quiz (only create questions if quiz is newly created)
	var quizCount int64
	db.Model(&models.Assessment{}).
		Where("assignment_id = ? AND title = ?", ta.ID, "Kuis 1: Dasar Pemrograman Web").
		Count(&quizCount)
	if quizCount == 0 {
		duration := 15
		opt1, _ := json.Marshal([]string{"HyperText Markup Language", "High Text Machine Language", "Hyperlink Text Management", "Home Tool Markup Language"})
		opt2, _ := json.Marshal([]string{"200 OK", "404 Not Found", "500 Internal Server Error", "301 Moved Permanently"})
		ans0 := 0

		quiz := models.Assessment{
			AssignmentID:    ta.ID,
			Type:            models.AssessmentQuiz,
			Title:           "Kuis 1: Dasar Pemrograman Web",
			Description:     "Kuis pilihan ganda singkat untuk menguji pemahaman dasar HTML dan HTTP.",
			DurationMinutes: &duration,
			MaxScore:        100,
			IsPublished:     true,
			CreatedBy:       guru.ID,
			Questions: []models.Question{
				{
					QuestionText:       "Apa kepanjangan dari HTML?",
					QuestionType:       models.QuestionMCQ,
					OptionsJSON:        string(opt1),
					CorrectOptionIndex: &ans0,
					Points:             50,
					OrderIndex:         0,
				},
				{
					QuestionText:       "Status kode HTTP yang menandakan permintaan berhasil adalah?",
					QuestionType:       models.QuestionMCQ,
					OptionsJSON:        string(opt2),
					CorrectOptionIndex: &ans0,
					Points:             50,
					OrderIndex:         1,
				},
			},
		}
		if err := db.Create(&quiz).Error; err != nil {
			return err
		}
	}

	return nil
}

func ensureUser(db *gorm.DB, name, email, rawPassword string, role models.UserRole) (models.User, error) {
	var existing models.User
	if err := db.Where("email = ?", email).First(&existing).Error; err == nil {
		return existing, nil
	}

	hash, err := utils.HashPassword(rawPassword)
	if err != nil {
		return models.User{}, err
	}

	user := models.User{
		Name:         name,
		Email:        email,
		PasswordHash: hash,
		Role:         role,
		IsActive:     true,
	}
	if err := db.Create(&user).Error; err != nil {
		return models.User{}, err
	}

	log.Printf("Seeded demo %s: %s (password: %s)", role, email, rawPassword)
	return user, nil
}
