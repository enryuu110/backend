package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

type MonitoringHandler struct {
	db *gorm.DB
}

func NewMonitoringHandler(db *gorm.DB) *MonitoringHandler {
	return &MonitoringHandler{db: db}
}

func (h *MonitoringHandler) GetFilters(c *gin.Context) {
	var majors []models.Major
	var classes []models.Class
	var subjects []models.Subject
	var years []string

	h.db.Order("code ASC").Find(&majors)
	h.db.Preload("Major").Order("name ASC").Find(&classes)
	h.db.Order("code ASC").Find(&subjects)
	h.db.Model(&models.TeachingAssignment{}).
		Distinct("academic_year").
		Order("academic_year DESC").
		Pluck("academic_year", &years)

	utils.Success(c, http.StatusOK, "Monitoring filters fetched", gin.H{
		"majors":        majors,
		"classes":       classes,
		"subjects":      subjects,
		"academicYears": years,
	})
}

type majorAvgRow struct {
	MajorCode    string  `json:"majorCode"`
	MajorName    string  `json:"majorName"`
	AverageScore float64 `json:"averageScore"`
	GradedCount  int64   `json:"gradedCount"`
}

type classAvgRow struct {
	ClassID      uint    `json:"classId"`
	ClassName    string  `json:"className"`
	MajorName    string  `json:"majorName"`
	AverageScore float64 `json:"averageScore"`
	GradedCount  int64   `json:"gradedCount"`
}

func (h *MonitoringHandler) GetOverview(c *gin.Context) {
	var totalTeachers, totalStudents, totalClasses, totalSubjects int64
	var totalMaterials, totalAssessments, totalSubmissions int64

	h.db.Model(&models.User{}).Where("role = ? AND is_active = ?", models.RoleGuru, true).Count(&totalTeachers)
	h.db.Model(&models.User{}).Where("role = ? AND is_active = ?", models.RoleSiswa, true).Count(&totalStudents)
	h.db.Model(&models.Class{}).Count(&totalClasses)
	h.db.Model(&models.Subject{}).Count(&totalSubjects)
	h.db.Model(&models.Material{}).Where("is_published = ?", true).Count(&totalMaterials)
	h.db.Model(&models.Assessment{}).Where("is_published = ?", true).Count(&totalAssessments)
	h.db.Model(&models.Submission{}).Count(&totalSubmissions)

	var schoolAvg struct {
		Avg *float64
	}
	h.db.Model(&models.Submission{}).
		Select("AVG(score) as avg").
		Where("status = ? AND score IS NOT NULL", models.SubmissionGraded).
		Scan(&schoolAvg)

	majorAvgs := make([]majorAvgRow, 0)
	h.db.Table("submissions s").
		Select("m.code as major_code, m.name as major_name, ROUND(AVG(s.score), 2) as average_score, COUNT(s.id) as graded_count").
		Joins("JOIN assessments a ON a.id = s.assessment_id").
		Joins("JOIN teaching_assignments ta ON ta.id = a.assignment_id").
		Joins("JOIN classes c ON c.id = ta.class_id").
		Joins("JOIN majors m ON m.id = c.major_id").
		Where("s.status = ? AND s.score IS NOT NULL", models.SubmissionGraded).
		Group("m.id, m.code, m.name").
		Order("average_score DESC").
		Scan(&majorAvgs)

	classAvgs := make([]classAvgRow, 0)
	h.db.Table("submissions s").
		Select("c.id as class_id, c.name as class_name, m.name as major_name, ROUND(AVG(s.score), 2) as average_score, COUNT(s.id) as graded_count").
		Joins("JOIN assessments a ON a.id = s.assessment_id").
		Joins("JOIN teaching_assignments ta ON ta.id = a.assignment_id").
		Joins("JOIN classes c ON c.id = ta.class_id").
		Joins("JOIN majors m ON m.id = c.major_id").
		Where("s.status = ? AND s.score IS NOT NULL", models.SubmissionGraded).
		Group("c.id, c.name, m.name").
		Order("average_score DESC").
		Scan(&classAvgs)

	avgVal := 0.0
	if schoolAvg.Avg != nil {
		avgVal = *schoolAvg.Avg
	}

	utils.Success(c, http.StatusOK, "Monitoring overview fetched", gin.H{
		"totalTeachers":      totalTeachers,
		"totalStudents":      totalStudents,
		"totalClasses":       totalClasses,
		"totalSubjects":      totalSubjects,
		"totalMaterials":     totalMaterials,
		"totalAssessments":   totalAssessments,
		"totalSubmissions":   totalSubmissions,
		"schoolAverageScore": avgVal,
		"averageByMajor":     majorAvgs,
		"averageByClass":     classAvgs,
	})
}

type teacherMonitoringRow struct {
	AssignmentID           uint    `json:"assignmentId"`
	TeacherName            string  `json:"teacherName"`
	TeacherEmail           string  `json:"teacherEmail"`
	NIP                    string  `json:"nip"`
	ClassName              string  `json:"className"`
	MajorName              string  `json:"majorName"`
	SubjectCode            string  `json:"subjectCode"`
	SubjectName            string  `json:"subjectName"`
	AcademicYear           string  `json:"academicYear"`
	Semester               string  `json:"semester"`
	MaterialCount          int64   `json:"materialCount"`
	AssessmentCount        int64   `json:"assessmentCount"`
	GradedSubmissionCount  int64   `json:"gradedSubmissionCount"`
	PendingSubmissionCount int64   `json:"pendingSubmissionCount"`
	AverageScore           float64 `json:"averageScore"`
}

func (h *MonitoringHandler) queryTeacherMonitoring(c *gin.Context) ([]teacherMonitoringRow, error) {
	query := h.db.Model(&models.TeachingAssignment{}).
		Preload("Teacher.GuruProfile").
		Preload("Class.Major").
		Preload("Subject").
		Joins("JOIN classes c ON c.id = teaching_assignments.class_id")

	if year := strings.TrimSpace(c.Query("academicYear")); year != "" {
		query = query.Where("teaching_assignments.academic_year = ?", year)
	}
	if sem := c.Query("semester"); sem != "" {
		query = query.Where("teaching_assignments.semester = ?", sem)
	}
	if majorID := c.Query("majorId"); majorID != "" {
		query = query.Where("c.major_id = ?", majorID)
	}
	if classID := c.Query("classId"); classID != "" {
		query = query.Where("teaching_assignments.class_id = ?", classID)
	}
	if subjectID := c.Query("subjectId"); subjectID != "" {
		query = query.Where("teaching_assignments.subject_id = ?", subjectID)
	}

	var assignments []models.TeachingAssignment
	if err := query.Order("teaching_assignments.id DESC").Find(&assignments).Error; err != nil {
		return nil, err
	}

	rows := make([]teacherMonitoringRow, 0, len(assignments))
	for _, a := range assignments {
		var matCount, assCount, gradedCount, pendingCount int64
		h.db.Model(&models.Material{}).Where("assignment_id = ?", a.ID).Count(&matCount)
		h.db.Model(&models.Assessment{}).Where("assignment_id = ?", a.ID).Count(&assCount)

		h.db.Table("submissions s").
			Joins("JOIN assessments ass ON ass.id = s.assessment_id").
			Where("ass.assignment_id = ? AND s.status = ?", a.ID, models.SubmissionGraded).
			Count(&gradedCount)

		h.db.Table("submissions s").
			Joins("JOIN assessments ass ON ass.id = s.assessment_id").
			Where("ass.assignment_id = ? AND s.status IN ?", a.ID, []models.SubmissionStatus{
				models.SubmissionSubmitted,
				models.SubmissionLate,
			}).
			Count(&pendingCount)

		var avgRes struct {
			Avg *float64
		}
		h.db.Table("submissions s").
			Select("ROUND(AVG(s.score), 2) as avg").
			Joins("JOIN assessments ass ON ass.id = s.assessment_id").
			Where("ass.assignment_id = ? AND s.status = ? AND s.score IS NOT NULL", a.ID, models.SubmissionGraded).
			Scan(&avgRes)

		avgScore := 0.0
		if avgRes.Avg != nil {
			avgScore = *avgRes.Avg
		}

		nip := ""
		teacherName := ""
		teacherEmail := ""
		if a.Teacher != nil {
			teacherName = a.Teacher.Name
			teacherEmail = a.Teacher.Email
			if a.Teacher.GuruProfile != nil && a.Teacher.GuruProfile.NIP != nil {
				nip = *a.Teacher.GuruProfile.NIP
			}
		}

		className := ""
		majorName := ""
		if a.Class != nil {
			className = a.Class.Name
			if a.Class.Major != nil {
				majorName = a.Class.Major.Name
			}
		}

		subjectCode := ""
		subjectName := ""
		if a.Subject != nil {
			subjectCode = a.Subject.Code
			subjectName = a.Subject.Name
		}

		rows = append(rows, teacherMonitoringRow{
			AssignmentID:           a.ID,
			TeacherName:            teacherName,
			TeacherEmail:           teacherEmail,
			NIP:                    nip,
			ClassName:              className,
			MajorName:              majorName,
			SubjectCode:            subjectCode,
			SubjectName:            subjectName,
			AcademicYear:           a.AcademicYear,
			Semester:               a.Semester,
			MaterialCount:          matCount,
			AssessmentCount:        assCount,
			GradedSubmissionCount:  gradedCount,
			PendingSubmissionCount: pendingCount,
			AverageScore:           avgScore,
		})
	}

	return rows, nil
}

func (h *MonitoringHandler) ListTeachers(c *gin.Context) {
	rows, err := h.queryTeacherMonitoring(c)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch teacher monitoring data")
		return
	}
	utils.Success(c, http.StatusOK, "Teacher monitoring fetched", rows)
}

type gradeMonitoringRow struct {
	SubmissionID    uint       `json:"submissionId"`
	StudentName     string     `json:"studentName"`
	NISN            string     `json:"nisn"`
	ClassName       string     `json:"className"`
	MajorName       string     `json:"majorName"`
	SubjectCode     string     `json:"subjectCode"`
	SubjectName     string     `json:"subjectName"`
	TeacherName     string     `json:"teacherName"`
	AssessmentTitle string     `json:"assessmentTitle"`
	AssessmentType  string     `json:"assessmentType"`
	MaxScore        int        `json:"maxScore"`
	Score           *float64   `json:"score"`
	Status          string     `json:"status"`
	AcademicYear    string     `json:"academicYear"`
	Semester        string     `json:"semester"`
	SubmittedAt     *time.Time `json:"submittedAt"`
}

func (h *MonitoringHandler) queryGradeMonitoring(c *gin.Context) ([]gradeMonitoringRow, error) {
	query := h.db.Table("submissions s").
		Select(`
			s.id as submission_id,
			u.name as student_name,
			COALESCE(sp.nisn, '') as nisn,
			c.name as class_name,
			m.name as major_name,
			sub.code as subject_code,
			sub.name as subject_name,
			t.name as teacher_name,
			a.title as assessment_title,
			a.type as assessment_type,
			a.max_score as max_score,
			s.score as score,
			s.status as status,
			ta.academic_year as academic_year,
			ta.semester as semester,
			s.submitted_at as submitted_at
		`).
		Joins("JOIN users u ON u.id = s.student_id").
		Joins("LEFT JOIN siswa_profiles sp ON sp.user_id = u.id").
		Joins("JOIN assessments a ON a.id = s.assessment_id").
		Joins("JOIN teaching_assignments ta ON ta.id = a.assignment_id").
		Joins("JOIN classes c ON c.id = ta.class_id").
		Joins("JOIN majors m ON m.id = c.major_id").
		Joins("JOIN subjects sub ON sub.id = ta.subject_id").
		Joins("JOIN users t ON t.id = ta.teacher_id")

	if year := strings.TrimSpace(c.Query("academicYear")); year != "" {
		query = query.Where("ta.academic_year = ?", year)
	}
	if sem := c.Query("semester"); sem != "" {
		query = query.Where("ta.semester = ?", sem)
	}
	if majorID := c.Query("majorId"); majorID != "" {
		query = query.Where("c.major_id = ?", majorID)
	}
	if classID := c.Query("classId"); classID != "" {
		query = query.Where("ta.class_id = ?", classID)
	}
	if subjectID := c.Query("subjectId"); subjectID != "" {
		query = query.Where("ta.subject_id = ?", subjectID)
	}

	rows := make([]gradeMonitoringRow, 0)
	if err := query.Order("s.id DESC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (h *MonitoringHandler) ListGrades(c *gin.Context) {
	rows, err := h.queryGradeMonitoring(c)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch grade monitoring data")
		return
	}
	utils.Success(c, http.StatusOK, "Grade monitoring fetched", rows)
}

func (h *MonitoringHandler) ExportAcademicReport(c *gin.Context) {
	teacherRows, err := h.queryTeacherMonitoring(c)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to query teacher monitoring for export")
		return
	}
	gradeRows, err := h.queryGradeMonitoring(c)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to query grade monitoring for export")
		return
	}

	f := excelize.NewFile()
	defer f.Close()

	// Sheet 1: Monitoring Guru & Mapel
	sheet1 := "Monitoring Guru & Mapel"
	f.SetSheetName(f.GetSheetName(0), sheet1)
	_ = f.SetSheetRow(sheet1, "A1", &[]string{
		"Guru", "NIP", "Email", "Kelas", "Jurusan", "Kode Mapel", "Mata Pelajaran",
		"Tahun Ajaran", "Semester", "Jumlah Materi", "Jumlah Assessment",
		"Sudah Dinilai", "Menunggu Nilai", "Rata-rata Nilai",
	})
	for idx, r := range teacherRows {
		rowAxis := fmt.Sprintf("A%d", idx+2)
		_ = f.SetSheetRow(sheet1, rowAxis, &[]any{
			r.TeacherName, r.NIP, r.TeacherEmail, r.ClassName, r.MajorName,
			r.SubjectCode, r.SubjectName, r.AcademicYear, r.Semester,
			r.MaterialCount, r.AssessmentCount, r.GradedSubmissionCount,
			r.PendingSubmissionCount, r.AverageScore,
		})
	}

	// Sheet 2: Rekap Nilai Sekolah
	sheet2 := "Rekap Nilai Sekolah"
	_, _ = f.NewSheet(sheet2)
	_ = f.SetSheetRow(sheet2, "A1", &[]string{
		"Nama Siswa", "NISN", "Kelas", "Jurusan", "Mata Pelajaran", "Guru",
		"Judul Assessment", "Jenis", "Nilai", "Nilai Maks", "Status", "Tahun Ajaran", "Semester",
	})
	for idx, g := range gradeRows {
		rowAxis := fmt.Sprintf("A%d", idx+2)
		var scoreVal any = ""
		if g.Score != nil {
			scoreVal = *g.Score
		}
		_ = f.SetSheetRow(sheet2, rowAxis, &[]any{
			g.StudentName, g.NISN, g.ClassName, g.MajorName, g.SubjectName,
			g.TeacherName, g.AssessmentTitle, g.AssessmentType, scoreVal,
			g.MaxScore, g.Status, g.AcademicYear, g.Semester,
		})
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to generate Excel report")
		return
	}

	filename := fmt.Sprintf("laporan_akademik_%s.xlsx", time.Now().Format("20060102_1504"))
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}
