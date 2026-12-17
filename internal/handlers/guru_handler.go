package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lms-arya-backend/internal/middleware"
	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GuruHandler struct {
	db *gorm.DB
}

func NewGuruHandler(db *gorm.DB) *GuruHandler {
	return &GuruHandler{db: db}
}

func currentUserID(c *gin.Context) (uint, bool) {
	val, exists := c.Get(middleware.ContextUserIDKey)
	if !exists {
		return 0, false
	}
	id, ok := val.(uint)
	return id, ok
}

func (h *GuruHandler) verifyTeacherAssignment(teacherID, assignmentID uint) (*models.TeachingAssignment, error) {
	var assignment models.TeachingAssignment
	err := h.db.Where("id = ? AND teacher_id = ?", assignmentID, teacherID).First(&assignment).Error
	if err != nil {
		return nil, err
	}
	return &assignment, nil
}

// ---------- Overview ----------

func (h *GuruHandler) GetOverview(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var pendingGradingCount int64
	h.db.Model(&models.Submission{}).
		Joins("JOIN assessments a ON a.id = submissions.assessment_id").
		Where("a.created_by = ? AND submissions.status IN ?", teacherID, []models.SubmissionStatus{
			models.SubmissionSubmitted,
			models.SubmissionLate,
		}).
		Count(&pendingGradingCount)

	type countRow struct {
		ClassID uint
		Total   int64
	}
	var counts []countRow
	h.db.Model(&models.SiswaProfile{}).
		Select("class_id, COUNT(*) as total").
		Where("class_id IS NOT NULL").
		Group("class_id").
		Scan(&counts)

	studentCounts := make(map[uint]int64, len(counts))
	for _, r := range counts {
		studentCounts[r.ClassID] = r.Total
	}

	utils.Success(c, http.StatusOK, "Guru overview fetched", gin.H{
		"pendingGradingCount": pendingGradingCount,
		"studentCounts":       studentCounts,
	})
}

// ---------- Assignments ----------

func (h *GuruHandler) ListMyAssignments(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var assignments []models.TeachingAssignment
	if err := h.db.
		Preload("Class.Major").
		Preload("Subject").
		Where("teacher_id = ?", teacherID).
		Order("id DESC").
		Find(&assignments).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch teaching assignments")
		return
	}
	utils.Success(c, http.StatusOK, "Teaching assignments fetched", assignments)
}

// ---------- Local File Upload ----------

func (h *GuruHandler) UploadFile(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "File is required")
		return
	}

	if file.Size > 10*1024*1024 {
		utils.Error(c, http.StatusBadRequest, "File size exceeds 10MB limit")
		return
	}

	if err := os.MkdirAll("uploads", 0755); err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to prepare upload directory")
		return
	}

	cleanName := strings.ReplaceAll(filepath.Base(file.Filename), " ", "_")
	storedName := fmt.Sprintf("%d_%s", time.Now().UnixNano(), cleanName)
	dst := filepath.Join("uploads", storedName)

	if err := c.SaveUploadedFile(file, dst); err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to save uploaded file")
		return
	}

	utils.Success(c, http.StatusCreated, "File uploaded", gin.H{
		"fileName": file.Filename,
		"fileUrl":  "/uploads/" + storedName,
	})
}

// ---------- Materials ----------

type materialRequest struct {
	AssignmentID   uint   `json:"assignmentId" binding:"required"`
	Title          string `json:"title" binding:"required"`
	Content        string `json:"content"`
	AttachmentName string `json:"attachmentName"`
	AttachmentURL  string `json:"attachmentUrl"`
	IsPublished    *bool  `json:"isPublished"`
}

func (h *GuruHandler) ListMaterials(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	query := h.db.Model(&models.Material{}).
		Preload("Assignment.Class").
		Preload("Assignment.Subject").
		Where("created_by = ?", teacherID)

	if assignmentID := c.Query("assignmentId"); assignmentID != "" {
		query = query.Where("assignment_id = ?", assignmentID)
	}

	var materials []models.Material
	if err := query.Order("id DESC").Find(&materials).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch materials")
		return
	}
	utils.Success(c, http.StatusOK, "Materials fetched", materials)
}

func (h *GuruHandler) CreateMaterial(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req materialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid material payload: "+err.Error())
		return
	}

	if _, err := h.verifyTeacherAssignment(teacherID, req.AssignmentID); err != nil {
		utils.Error(c, http.StatusForbidden, "You are not assigned to this class and subject")
		return
	}

	published := true
	if req.IsPublished != nil {
		published = *req.IsPublished
	}

	material := models.Material{
		AssignmentID:   req.AssignmentID,
		Title:          strings.TrimSpace(req.Title),
		Content:        req.Content,
		AttachmentName: strings.TrimSpace(req.AttachmentName),
		AttachmentURL:  strings.TrimSpace(req.AttachmentURL),
		IsPublished:    published,
		CreatedBy:      teacherID,
	}

	if err := h.db.Create(&material).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to create material")
		return
	}

	h.db.Preload("Assignment.Class").Preload("Assignment.Subject").First(&material, material.ID)
	utils.Success(c, http.StatusCreated, "Material created", material)
}

func (h *GuruHandler) UpdateMaterial(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req materialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid material payload")
		return
	}

	var material models.Material
	if err := h.db.Where("id = ? AND created_by = ?", id, teacherID).First(&material).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Material not found")
		return
	}

	if _, err := h.verifyTeacherAssignment(teacherID, req.AssignmentID); err != nil {
		utils.Error(c, http.StatusForbidden, "You are not assigned to this class and subject")
		return
	}

	material.AssignmentID = req.AssignmentID
	material.Title = strings.TrimSpace(req.Title)
	material.Content = req.Content
	material.AttachmentName = strings.TrimSpace(req.AttachmentName)
	material.AttachmentURL = strings.TrimSpace(req.AttachmentURL)
	if req.IsPublished != nil {
		material.IsPublished = *req.IsPublished
	}

	if err := h.db.Save(&material).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to update material")
		return
	}

	h.db.Preload("Assignment.Class").Preload("Assignment.Subject").First(&material, material.ID)
	utils.Success(c, http.StatusOK, "Material updated", material)
}

func (h *GuruHandler) DeleteMaterial(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	res := h.db.Where("id = ? AND created_by = ?", id, teacherID).Delete(&models.Material{})
	if res.Error != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to delete material")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "Material not found")
		return
	}
	utils.Success(c, http.StatusOK, "Material deleted", nil)
}

// ---------- Assessments (Assignment, Quiz, Exam) ----------

type questionInput struct {
	QuestionText       string              `json:"questionText" binding:"required"`
	QuestionType       models.QuestionType `json:"questionType" binding:"required,oneof=mcq essay"`
	Options            []string            `json:"options"`
	CorrectOptionIndex *int                `json:"correctOptionIndex"`
	Points             int                 `json:"points"`
}

type assessmentRequest struct {
	AssignmentID    uint                  `json:"assignmentId" binding:"required"`
	Type            models.AssessmentType `json:"type" binding:"required,oneof=assignment quiz exam"`
	Title           string                `json:"title" binding:"required"`
	Description     string                `json:"description"`
	DueDate         *time.Time            `json:"dueDate"`
	DurationMinutes *int                  `json:"durationMinutes"`
	MaxScore        int                   `json:"maxScore"`
	IsPublished     *bool                 `json:"isPublished"`
	Questions       []questionInput       `json:"questions"`
}

func (h *GuruHandler) ListAssessments(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	query := h.db.Model(&models.Assessment{}).
		Preload("Assignment.Class").
		Preload("Assignment.Subject").
		Preload("Questions", func(db *gorm.DB) *gorm.DB {
			return db.Order("order_index ASC")
		}).
		Where("created_by = ?", teacherID)

	if assignmentID := c.Query("assignmentId"); assignmentID != "" {
		query = query.Where("assignment_id = ?", assignmentID)
	}
	if assessmentType := c.Query("type"); assessmentType != "" {
		query = query.Where("type = ?", assessmentType)
	}

	var assessments []models.Assessment
	if err := query.Order("id DESC").Find(&assessments).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch assessments")
		return
	}
	utils.Success(c, http.StatusOK, "Assessments fetched", assessments)
}

func (h *GuruHandler) CreateAssessment(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req assessmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid assessment payload: "+err.Error())
		return
	}

	if _, err := h.verifyTeacherAssignment(teacherID, req.AssignmentID); err != nil {
		utils.Error(c, http.StatusForbidden, "You are not assigned to this class and subject")
		return
	}

	published := true
	if req.IsPublished != nil {
		published = *req.IsPublished
	}
	maxScore := req.MaxScore
	if maxScore <= 0 {
		maxScore = 100
	}

	assessment := models.Assessment{
		AssignmentID:    req.AssignmentID,
		Type:            req.Type,
		Title:           strings.TrimSpace(req.Title),
		Description:     req.Description,
		DueDate:         req.DueDate,
		DurationMinutes: req.DurationMinutes,
		MaxScore:        maxScore,
		IsPublished:     published,
		CreatedBy:       teacherID,
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&assessment).Error; err != nil {
			return err
		}
		for idx, q := range req.Questions {
			optBytes, _ := json.Marshal(q.Options)
			pts := q.Points
			if pts <= 0 {
				pts = 10
			}
			question := models.Question{
				AssessmentID:       assessment.ID,
				QuestionText:       strings.TrimSpace(q.QuestionText),
				QuestionType:       q.QuestionType,
				OptionsJSON:        string(optBytes),
				CorrectOptionIndex: q.CorrectOptionIndex,
				Points:             pts,
				OrderIndex:         idx,
			}
			if err := tx.Create(&question).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to create assessment")
		return
	}

	h.db.Preload("Assignment.Class").Preload("Assignment.Subject").Preload("Questions").First(&assessment, assessment.ID)
	utils.Success(c, http.StatusCreated, "Assessment created", assessment)
}

func (h *GuruHandler) UpdateAssessment(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req assessmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid assessment payload")
		return
	}

	var assessment models.Assessment
	if err := h.db.Where("id = ? AND created_by = ?", id, teacherID).First(&assessment).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Assessment not found")
		return
	}

	if _, err := h.verifyTeacherAssignment(teacherID, req.AssignmentID); err != nil {
		utils.Error(c, http.StatusForbidden, "You are not assigned to this class and subject")
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		assessment.AssignmentID = req.AssignmentID
		assessment.Type = req.Type
		assessment.Title = strings.TrimSpace(req.Title)
		assessment.Description = req.Description
		assessment.DueDate = req.DueDate
		assessment.DurationMinutes = req.DurationMinutes
		if req.MaxScore > 0 {
			assessment.MaxScore = req.MaxScore
		}
		if req.IsPublished != nil {
			assessment.IsPublished = *req.IsPublished
		}
		if err := tx.Save(&assessment).Error; err != nil {
			return err
		}

		if err := tx.Where("assessment_id = ?", assessment.ID).Delete(&models.Question{}).Error; err != nil {
			return err
		}
		for idx, q := range req.Questions {
			optBytes, _ := json.Marshal(q.Options)
			pts := q.Points
			if pts <= 0 {
				pts = 10
			}
			question := models.Question{
				AssessmentID:       assessment.ID,
				QuestionText:       strings.TrimSpace(q.QuestionText),
				QuestionType:       q.QuestionType,
				OptionsJSON:        string(optBytes),
				CorrectOptionIndex: q.CorrectOptionIndex,
				Points:             pts,
				OrderIndex:         idx,
			}
			if err := tx.Create(&question).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to update assessment")
		return
	}

	h.db.Preload("Assignment.Class").Preload("Assignment.Subject").Preload("Questions").First(&assessment, assessment.ID)
	utils.Success(c, http.StatusOK, "Assessment updated", assessment)
}

func (h *GuruHandler) DeleteAssessment(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	res := h.db.Where("id = ? AND created_by = ?", id, teacherID).Delete(&models.Assessment{})
	if res.Error != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to delete assessment")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "Assessment not found")
		return
	}
	utils.Success(c, http.StatusOK, "Assessment deleted", nil)
}

// ---------- Submissions & Grading ----------

type studentSubmissionRow struct {
	Student    models.User        `json:"student"`
	Status     string             `json:"status"` // not_submitted | submitted | late | graded
	Submission *models.Submission `json:"submission"`
}

func (h *GuruHandler) ListAssessmentSubmissions(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	assessmentID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var assessment models.Assessment
	if err := h.db.
		Preload("Assignment.Class").
		Preload("Assignment.Subject").
		Preload("Questions", func(db *gorm.DB) *gorm.DB {
			return db.Order("order_index ASC")
		}).
		Where("id = ? AND created_by = ?", assessmentID, teacherID).
		First(&assessment).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Assessment not found")
		return
	}

	// Fetch all students in the class linked to this TeachingAssignment
	var students []models.User
	if assessment.Assignment != nil {
		h.db.Model(&models.User{}).
			Preload("SiswaProfile").
			Joins("JOIN siswa_profiles ON siswa_profiles.user_id = users.id").
			Where("users.role = ? AND siswa_profiles.class_id = ?", models.RoleSiswa, assessment.Assignment.ClassID).
			Order("users.name ASC").
			Find(&students)
	}

	var submissions []models.Submission
	h.db.Preload("Answers").Where("assessment_id = ?", assessmentID).Find(&submissions)

	subByStudent := make(map[uint]models.Submission, len(submissions))
	for _, s := range submissions {
		subByStudent[s.StudentID] = s
	}

	rows := make([]studentSubmissionRow, 0, len(students))
	for _, st := range students {
		if sub, found := subByStudent[st.ID]; found {
			subCopy := sub
			rows = append(rows, studentSubmissionRow{
				Student:    st,
				Status:     string(sub.Status),
				Submission: &subCopy,
			})
		} else {
			rows = append(rows, studentSubmissionRow{
				Student:    st,
				Status:     "not_submitted",
				Submission: nil,
			})
		}
	}

	utils.Success(c, http.StatusOK, "Submissions fetched", gin.H{
		"assessment": assessment,
		"rows":       rows,
	})
}

type gradeSubmissionRequest struct {
	Score    float64 `json:"score" binding:"required,gte=0"`
	Feedback string  `json:"feedback"`
}

func (h *GuruHandler) GradeSubmission(c *gin.Context) {
	teacherID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	submissionID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req gradeSubmissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid grade payload")
		return
	}

	var submission models.Submission
	if err := h.db.Preload("Assessment").First(&submission, submissionID).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Submission not found")
		return
	}

	if submission.Assessment == nil || submission.Assessment.CreatedBy != teacherID {
		utils.Error(c, http.StatusForbidden, "You do not have permission to grade this submission")
		return
	}

	now := time.Now()
	submission.Score = &req.Score
	submission.Feedback = strings.TrimSpace(req.Feedback)
	submission.Status = models.SubmissionGraded
	submission.GradedBy = &teacherID
	submission.GradedAt = &now

	if err := h.db.Save(&submission).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to save grade")
		return
	}

	utils.Success(c, http.StatusOK, "Submission graded", submission)
}
