package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SiswaHandler struct {
	db *gorm.DB
}

func NewSiswaHandler(db *gorm.DB) *SiswaHandler {
	return &SiswaHandler{db: db}
}

func (h *SiswaHandler) getStudentClassID(userID uint) (uint, error) {
	var profile models.SiswaProfile
	if err := h.db.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		return 0, err
	}
	if profile.ClassID == nil || *profile.ClassID == 0 {
		return 0, gorm.ErrRecordNotFound
	}
	return *profile.ClassID, nil
}

// ---------- Courses (Mapel Kelas Siswa) ----------

func (h *SiswaHandler) ListCourses(c *gin.Context) {
	studentID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	classID, err := h.getStudentClassID(studentID)
	if err != nil {
		utils.Success(c, http.StatusOK, "Student has no class assigned yet", []models.TeachingAssignment{})
		return
	}

	var courses []models.TeachingAssignment
	if err := h.db.
		Preload("Teacher").
		Preload("Class.Major").
		Preload("Subject").
		Where("class_id = ?", classID).
		Order("id DESC").
		Find(&courses).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch courses")
		return
	}
	utils.Success(c, http.StatusOK, "Courses fetched", courses)
}

// ---------- Materials (Published) ----------

func (h *SiswaHandler) ListMaterials(c *gin.Context) {
	studentID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	classID, err := h.getStudentClassID(studentID)
	if err != nil {
		utils.Success(c, http.StatusOK, "No class assigned", []models.Material{})
		return
	}

	query := h.db.Model(&models.Material{}).
		Preload("Assignment.Subject").
		Preload("Assignment.Teacher").
		Joins("JOIN teaching_assignments ta ON ta.id = materials.assignment_id").
		Where("ta.class_id = ? AND materials.is_published = ?", classID, true)

	if assignmentID := c.Query("assignmentId"); assignmentID != "" {
		query = query.Where("materials.assignment_id = ?", assignmentID)
	}

	var materials []models.Material
	if err := query.Order("materials.id DESC").Find(&materials).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch materials")
		return
	}
	utils.Success(c, http.StatusOK, "Materials fetched", materials)
}

// ---------- Upload Tugas ----------

func (h *SiswaHandler) UploadFile(c *gin.Context) {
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
	storedName := fmt.Sprintf("sub_%d_%s", time.Now().UnixNano(), cleanName)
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

// ---------- Assessments (Hide Answer Key) ----------

type siswaQuestionDTO struct {
	ID           uint                `json:"id"`
	QuestionText string              `json:"questionText"`
	QuestionType models.QuestionType `json:"questionType"`
	OptionsJSON  string              `json:"optionsJson"`
	Points       int                 `json:"points"`
	OrderIndex   int                 `json:"orderIndex"`
}

type siswaAssessmentDTO struct {
	ID              uint                       `json:"id"`
	AssignmentID    uint                       `json:"assignmentId"`
	Assignment      *models.TeachingAssignment `json:"assignment,omitempty"`
	Type            models.AssessmentType      `json:"type"`
	Title           string                     `json:"title"`
	Description     string                     `json:"description"`
	DueDate         *time.Time                 `json:"dueDate"`
	DurationMinutes *int                       `json:"durationMinutes"`
	MaxScore        int                        `json:"maxScore"`
	Questions       []siswaQuestionDTO         `json:"questions"`
	MySubmission    *models.Submission         `json:"mySubmission"`
	CreatedAt       time.Time                  `json:"createdAt"`
}

func (h *SiswaHandler) ListAssessments(c *gin.Context) {
	studentID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	classID, err := h.getStudentClassID(studentID)
	if err != nil {
		utils.Success(c, http.StatusOK, "No class assigned", []siswaAssessmentDTO{})
		return
	}

	var assessments []models.Assessment
	if err := h.db.Model(&models.Assessment{}).
		Preload("Assignment.Subject").
		Preload("Assignment.Teacher").
		Preload("Questions", func(db *gorm.DB) *gorm.DB {
			return db.Order("order_index ASC")
		}).
		Joins("JOIN teaching_assignments ta ON ta.id = assessments.assignment_id").
		Where("ta.class_id = ? AND assessments.is_published = ?", classID, true).
		Order("assessments.id DESC").
		Find(&assessments).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch assessments")
		return
	}

	var subs []models.Submission
	h.db.Where("student_id = ?", studentID).Find(&subs)
	subMap := make(map[uint]models.Submission, len(subs))
	for _, s := range subs {
		subMap[s.AssessmentID] = s
	}

	result := make([]siswaAssessmentDTO, 0, len(assessments))
	for _, a := range assessments {
		safeQuestions := make([]siswaQuestionDTO, 0, len(a.Questions))
		for _, q := range a.Questions {
			safeQuestions = append(safeQuestions, siswaQuestionDTO{
				ID:           q.ID,
				QuestionText: q.QuestionText,
				QuestionType: q.QuestionType,
				OptionsJSON:  q.OptionsJSON,
				Points:       q.Points,
				OrderIndex:   q.OrderIndex,
			})
		}

		var mySub *models.Submission
		if s, ok := subMap[a.ID]; ok {
			sCopy := s
			mySub = &sCopy
		}

		result = append(result, siswaAssessmentDTO{
			ID:              a.ID,
			AssignmentID:    a.AssignmentID,
			Assignment:      a.Assignment,
			Type:            a.Type,
			Title:           a.Title,
			Description:     a.Description,
			DueDate:         a.DueDate,
			DurationMinutes: a.DurationMinutes,
			MaxScore:        a.MaxScore,
			Questions:       safeQuestions,
			MySubmission:    mySub,
			CreatedAt:       a.CreatedAt,
		})
	}

	utils.Success(c, http.StatusOK, "Assessments fetched", result)
}

// ---------- Submit Assessment ----------

type submitAnswerInput struct {
	QuestionID          uint   `json:"questionId" binding:"required"`
	SelectedOptionIndex *int   `json:"selectedOptionIndex"`
	EssayText           string `json:"essayText"`
}

type submitAssessmentRequest struct {
	TextAnswer     string              `json:"textAnswer"`
	AttachmentName string              `json:"attachmentName"`
	AttachmentURL  string              `json:"attachmentUrl"`
	Answers        []submitAnswerInput `json:"answers"`
}

func (h *SiswaHandler) SubmitAssessment(c *gin.Context) {
	studentID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	assessmentID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	classID, err := h.getStudentClassID(studentID)
	if err != nil {
		utils.Error(c, http.StatusForbidden, "Student has no class assigned")
		return
	}

	var assessment models.Assessment
	if err := h.db.
		Preload("Assignment").
		Preload("Questions").
		Where("id = ? AND is_published = ?", assessmentID, true).
		First(&assessment).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Assessment not found")
		return
	}

	if assessment.Assignment == nil || assessment.Assignment.ClassID != classID {
		utils.Error(c, http.StatusForbidden, "Assessment does not belong to your class")
		return
	}

	var existingCount int64
	h.db.Model(&models.Submission{}).
		Where("assessment_id = ? AND student_id = ?", assessmentID, studentID).
		Count(&existingCount)
	if existingCount > 0 {
		utils.Error(c, http.StatusConflict, "You have already submitted this assessment")
		return
	}

	var req submitAssessmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid submission payload")
		return
	}

	now := time.Now()
	isLate := assessment.DueDate != nil && now.After(*assessment.DueDate)

	status := models.SubmissionSubmitted
	if isLate {
		status = models.SubmissionLate
	}

	var autoScore *float64
	var gradedAt *time.Time
	answerRows := make([]models.SubmissionAnswer, 0, len(req.Answers))

	if assessment.Type != models.AssessmentAssignment {
		questionByID := make(map[uint]models.Question, len(assessment.Questions))
		hasEssay := false
		for _, q := range assessment.Questions {
			questionByID[q.ID] = q
			if q.QuestionType == models.QuestionEssay {
				hasEssay = true
			}
		}

		totalMCQ := 0.0
		for _, ans := range req.Answers {
			q, exists := questionByID[ans.QuestionID]
			if !exists {
				continue
			}

			var earned *float64
			if q.QuestionType == models.QuestionMCQ &&
				ans.SelectedOptionIndex != nil &&
				q.CorrectOptionIndex != nil {
				pts := 0.0
				if *ans.SelectedOptionIndex == *q.CorrectOptionIndex {
					pts = float64(q.Points)
					totalMCQ += pts
				}
				earned = &pts
			}

			answerRows = append(answerRows, models.SubmissionAnswer{
				QuestionID:          ans.QuestionID,
				SelectedOptionIndex: ans.SelectedOptionIndex,
				EssayText:           strings.TrimSpace(ans.EssayText),
				EarnedPoints:        earned,
			})
		}

		autoScore = &totalMCQ
		if !hasEssay && len(assessment.Questions) > 0 {
			status = models.SubmissionGraded
			gradedAt = &now
		}
	}

	submission := models.Submission{
		AssessmentID:   assessmentID,
		StudentID:      studentID,
		TextAnswer:     strings.TrimSpace(req.TextAnswer),
		AttachmentName: strings.TrimSpace(req.AttachmentName),
		AttachmentURL:  strings.TrimSpace(req.AttachmentURL),
		Score:          autoScore,
		Status:         status,
		SubmittedAt:    &now,
		GradedAt:       gradedAt,
	}

	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&submission).Error; err != nil {
			return err
		}
		for i := range answerRows {
			answerRows[i].SubmissionID = submission.ID
		}
		if len(answerRows) > 0 {
			if err := tx.Create(&answerRows).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to save submission")
		return
	}

	h.db.Preload("Answers").First(&submission, submission.ID)
	utils.Success(c, http.StatusCreated, "Submission recorded", submission)
}

// ---------- Grades ----------

func (h *SiswaHandler) ListGrades(c *gin.Context) {
	studentID, ok := currentUserID(c)
	if !ok {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var submissions []models.Submission
	if err := h.db.
		Preload("Assessment.Assignment.Subject").
		Preload("Assessment.Assignment.Teacher").
		Where("student_id = ?", studentID).
		Order("id DESC").
		Find(&submissions).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch grades")
		return
	}

	utils.Success(c, http.StatusOK, "Grades fetched", submissions)
}
