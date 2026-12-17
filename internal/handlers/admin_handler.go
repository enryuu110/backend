package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AdminHandler struct {
	db *gorm.DB
}

func NewAdminHandler(db *gorm.DB) *AdminHandler {
	return &AdminHandler{db: db}
}

// ---------- Users ----------

type createUserRequest struct {
	Name           string          `json:"name" binding:"required"`
	Email          string          `json:"email" binding:"required,email"`
	Password       string          `json:"password" binding:"required,min=6"`
	Role           models.UserRole `json:"role" binding:"required"`
	NIP            *string         `json:"nip"`
	Specialization string          `json:"specialization"`
	NISN           *string         `json:"nisn"`
	ClassID        *uint           `json:"classId"`
	Phone          string          `json:"phone"`
	ParentPhone    string          `json:"parentPhone"`
}

type updateUserRequest struct {
	Name           string           `json:"name"`
	Email          string           `json:"email"`
	Password       string           `json:"password"`
	Role           *models.UserRole `json:"role"`
	IsActive       *bool            `json:"isActive"`
	NIP            *string          `json:"nip"`
	Specialization *string          `json:"specialization"`
	NISN           *string          `json:"nisn"`
	ClassID        *uint            `json:"classId"`
	Phone          *string          `json:"phone"`
	ParentPhone    *string          `json:"parentPhone"`
}

func (h *AdminHandler) ListUsers(c *gin.Context) {
	query := h.db.Model(&models.User{}).
		Preload("GuruProfile").
		Preload("SiswaProfile.Class")

	if role := c.Query("role"); role != "" {
		query = query.Where("role = ?", role)
	}
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		like := "%" + search + "%"
		query = query.Where("name LIKE ? OR email LIKE ?", like, like)
	}
	if classID := c.Query("classId"); classID != "" {
		query = query.Joins("JOIN siswa_profiles ON siswa_profiles.user_id = users.id").
			Where("siswa_profiles.class_id = ?", classID)
	}

	var users []models.User
	if err := query.Order("users.id DESC").Find(&users).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch users")
		return
	}
	utils.Success(c, http.StatusOK, "Users fetched", users)
}

func (h *AdminHandler) CreateUser(c *gin.Context) {
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid user payload: "+err.Error())
		return
	}
	if !req.Role.IsValid() {
		utils.Error(c, http.StatusBadRequest, "Invalid role")
		return
	}

	hash, err := utils.HashPassword(req.Password)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to hash password")
		return
	}

	user := models.User{
		Name:         strings.TrimSpace(req.Name),
		Email:        strings.ToLower(strings.TrimSpace(req.Email)),
		PasswordHash: hash,
		Role:         req.Role,
		IsActive:     true,
	}

	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		switch req.Role {
		case models.RoleGuru:
			profile := models.GuruProfile{
				UserID:         user.ID,
				NIP:            normalizeOptionalString(req.NIP),
				Phone:          strings.TrimSpace(req.Phone),
				Specialization: strings.TrimSpace(req.Specialization),
			}
			return tx.Create(&profile).Error
		case models.RoleSiswa:
			profile := models.SiswaProfile{
				UserID:      user.ID,
				NISN:        normalizeOptionalString(req.NISN),
				ClassID:     req.ClassID,
				Phone:       strings.TrimSpace(req.Phone),
				ParentPhone: strings.TrimSpace(req.ParentPhone),
			}
			return tx.Create(&profile).Error
		}
		return nil
	})
	if err != nil {
		utils.Error(c, http.StatusConflict, "Failed to create user (duplicate email/NIP/NISN or invalid classId)")
		return
	}

	h.db.Preload("GuruProfile").Preload("SiswaProfile.Class").First(&user, user.ID)
	utils.Success(c, http.StatusCreated, "User created", user)
}

func (h *AdminHandler) UpdateUser(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req updateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid update payload")
		return
	}

	var user models.User
	if err := h.db.Preload("GuruProfile").Preload("SiswaProfile").First(&user, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "User not found")
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if req.Name != "" {
			user.Name = strings.TrimSpace(req.Name)
		}
		if req.Email != "" {
			user.Email = strings.ToLower(strings.TrimSpace(req.Email))
		}
		if req.Password != "" {
			hash, err := utils.HashPassword(req.Password)
			if err != nil {
				return err
			}
			user.PasswordHash = hash
		}
		if req.Role != nil && req.Role.IsValid() {
			user.Role = *req.Role
		}
		if req.IsActive != nil {
			user.IsActive = *req.IsActive
		}
		if err := tx.Save(&user).Error; err != nil {
			return err
		}

		if user.Role == models.RoleGuru {
			profile := models.GuruProfile{UserID: user.ID}
			tx.Where("user_id = ?", user.ID).FirstOrCreate(&profile)
			if req.NIP != nil {
				profile.NIP = normalizeOptionalString(req.NIP)
			}
			if req.Phone != nil {
				profile.Phone = strings.TrimSpace(*req.Phone)
			}
			if req.Specialization != nil {
				profile.Specialization = strings.TrimSpace(*req.Specialization)
			}
			return tx.Save(&profile).Error
		}

		if user.Role == models.RoleSiswa {
			profile := models.SiswaProfile{UserID: user.ID}
			tx.Where("user_id = ?", user.ID).FirstOrCreate(&profile)
			if req.NISN != nil {
				profile.NISN = normalizeOptionalString(req.NISN)
			}
			if req.ClassID != nil {
				profile.ClassID = req.ClassID
			}
			if req.Phone != nil {
				profile.Phone = strings.TrimSpace(*req.Phone)
			}
			if req.ParentPhone != nil {
				profile.ParentPhone = strings.TrimSpace(*req.ParentPhone)
			}
			return tx.Save(&profile).Error
		}
		return nil
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "Failed to update user")
		return
	}

	h.db.Preload("GuruProfile").Preload("SiswaProfile.Class").First(&user, user.ID)
	utils.Success(c, http.StatusOK, "User updated", user)
}

func (h *AdminHandler) ToggleUserStatus(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	if me, exists := currentUserID(c); exists && me == id {
		utils.Error(c, http.StatusBadRequest, "Tidak dapat menonaktifkan akun Anda sendiri")
		return
	}

	var user models.User
	if err := h.db.First(&user, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "User not found")
		return
	}

	user.IsActive = !user.IsActive
	if err := h.db.Save(&user).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to toggle user status")
		return
	}
	utils.Success(c, http.StatusOK, "User status updated", user)
}

type resetPasswordRequest struct {
	Password string `json:"password" binding:"required,min=6"`
}

func (h *AdminHandler) ResetUserPassword(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req resetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Password minimal 6 karakter")
		return
	}

	var user models.User
	if err := h.db.First(&user, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "User not found")
		return
	}

	hash, err := utils.HashPassword(req.Password)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to hash password")
		return
	}

	user.PasswordHash = hash
	if err := h.db.Save(&user).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to reset password")
		return
	}
	utils.Success(c, http.StatusOK, "Password reset successfully", nil)
}

func (h *AdminHandler) DeleteUser(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	if me, exists := currentUserID(c); exists && me == id {
		utils.Error(c, http.StatusBadRequest, "Tidak dapat menghapus akun Anda sendiri")
		return
	}

	res := h.db.Delete(&models.User{}, id)
	if res.Error != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to delete user")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "User not found")
		return
	}
	utils.Success(c, http.StatusOK, "User deleted", nil)
}

// ---------- Majors (Jurusan) ----------

type majorRequest struct {
	Code        string `json:"code" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

func (h *AdminHandler) ListMajors(c *gin.Context) {
	var majors []models.Major
	if err := h.db.Order("code ASC").Find(&majors).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch majors")
		return
	}
	utils.Success(c, http.StatusOK, "Majors fetched", majors)
}

func (h *AdminHandler) CreateMajor(c *gin.Context) {
	var req majorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid major payload")
		return
	}
	major := models.Major{
		Code:        strings.ToUpper(strings.TrimSpace(req.Code)),
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}
	if err := h.db.Create(&major).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Major code already exists")
		return
	}
	utils.Success(c, http.StatusCreated, "Major created", major)
}

func (h *AdminHandler) UpdateMajor(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req majorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid major payload")
		return
	}

	var major models.Major
	if err := h.db.First(&major, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Major not found")
		return
	}

	major.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	major.Name = strings.TrimSpace(req.Name)
	major.Description = strings.TrimSpace(req.Description)
	if err := h.db.Save(&major).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Failed to update major")
		return
	}
	utils.Success(c, http.StatusOK, "Major updated", major)
}

func (h *AdminHandler) DeleteMajor(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	res := h.db.Delete(&models.Major{}, id)
	if res.Error != nil {
		utils.Error(c, http.StatusConflict, "Cannot delete major that is still referenced by classes")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "Major not found")
		return
	}
	utils.Success(c, http.StatusOK, "Major deleted", nil)
}

// ---------- Classes (Kelas) ----------

type classRequest struct {
	Name              string `json:"name" binding:"required"`
	GradeLevel        string `json:"gradeLevel" binding:"required,oneof=10 11 12"`
	MajorID           uint   `json:"majorId" binding:"required"`
	AcademicYear      string `json:"academicYear" binding:"required"`
	HomeroomTeacherID *uint  `json:"homeroomTeacherId"`
}

type classWithCount struct {
	models.Class
	StudentCount int64 `json:"studentCount"`
}

func (h *AdminHandler) ListClasses(c *gin.Context) {
	var classes []models.Class
	if err := h.db.Preload("Major").Preload("HomeroomTeacher").Order("name ASC").Find(&classes).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch classes")
		return
	}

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

	countMap := make(map[uint]int64, len(counts))
	for _, row := range counts {
		countMap[row.ClassID] = row.Total
	}

	result := make([]classWithCount, 0, len(classes))
	for _, cls := range classes {
		result = append(result, classWithCount{
			Class:        cls,
			StudentCount: countMap[cls.ID],
		})
	}
	utils.Success(c, http.StatusOK, "Classes fetched", result)
}

func (h *AdminHandler) ListClassStudents(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var students []models.User
	if err := h.db.Model(&models.User{}).
		Preload("SiswaProfile").
		Joins("JOIN siswa_profiles ON siswa_profiles.user_id = users.id").
		Where("users.role = ? AND siswa_profiles.class_id = ?", models.RoleSiswa, id).
		Order("users.name ASC").
		Find(&students).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch class students")
		return
	}
	utils.Success(c, http.StatusOK, "Class students fetched", students)
}

func (h *AdminHandler) CreateClass(c *gin.Context) {
	var req classRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid class payload: "+err.Error())
		return
	}

	cls := models.Class{
		Name:              strings.TrimSpace(req.Name),
		GradeLevel:        req.GradeLevel,
		MajorID:           req.MajorID,
		AcademicYear:      strings.TrimSpace(req.AcademicYear),
		HomeroomTeacherID: req.HomeroomTeacherID,
	}
	if err := h.db.Create(&cls).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Failed to create class (duplicate name/year or invalid majorId)")
		return
	}
	h.db.Preload("Major").Preload("HomeroomTeacher").First(&cls, cls.ID)
	utils.Success(c, http.StatusCreated, "Class created", cls)
}

func (h *AdminHandler) UpdateClass(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req classRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid class payload")
		return
	}

	var cls models.Class
	if err := h.db.First(&cls, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Class not found")
		return
	}

	cls.Name = strings.TrimSpace(req.Name)
	cls.GradeLevel = req.GradeLevel
	cls.MajorID = req.MajorID
	cls.AcademicYear = strings.TrimSpace(req.AcademicYear)
	cls.HomeroomTeacherID = req.HomeroomTeacherID

	if err := h.db.Save(&cls).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Failed to update class")
		return
	}
	h.db.Preload("Major").Preload("HomeroomTeacher").First(&cls, cls.ID)
	utils.Success(c, http.StatusOK, "Class updated", cls)
}

func (h *AdminHandler) DeleteClass(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var studentCount int64
	h.db.Model(&models.SiswaProfile{}).Where("class_id = ?", id).Count(&studentCount)
	if studentCount > 0 {
		utils.Error(c, http.StatusConflict, "Kelas tidak dapat dihapus karena masih memiliki siswa terdaftar")
		return
	}

	var assignCount int64
	h.db.Model(&models.TeachingAssignment{}).Where("class_id = ?", id).Count(&assignCount)
	if assignCount > 0 {
		utils.Error(c, http.StatusConflict, "Kelas tidak dapat dihapus karena masih memiliki penugasan guru")
		return
	}

	res := h.db.Delete(&models.Class{}, id)
	if res.Error != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to delete class")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "Class not found")
		return
	}
	utils.Success(c, http.StatusOK, "Class deleted", nil)
}

// ---------- Subjects (Mata Pelajaran) ----------

type subjectRequest struct {
	Code        string `json:"code" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

func (h *AdminHandler) ListSubjects(c *gin.Context) {
	var subjects []models.Subject
	if err := h.db.Order("code ASC").Find(&subjects).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch subjects")
		return
	}
	utils.Success(c, http.StatusOK, "Subjects fetched", subjects)
}

func (h *AdminHandler) CreateSubject(c *gin.Context) {
	var req subjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid subject payload")
		return
	}
	subject := models.Subject{
		Code:        strings.ToUpper(strings.TrimSpace(req.Code)),
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}
	if err := h.db.Create(&subject).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Subject code already exists")
		return
	}
	utils.Success(c, http.StatusCreated, "Subject created", subject)
}

func (h *AdminHandler) UpdateSubject(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req subjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid subject payload")
		return
	}

	var subject models.Subject
	if err := h.db.First(&subject, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Subject not found")
		return
	}

	subject.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	subject.Name = strings.TrimSpace(req.Name)
	subject.Description = strings.TrimSpace(req.Description)
	if err := h.db.Save(&subject).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Failed to update subject")
		return
	}
	utils.Success(c, http.StatusOK, "Subject updated", subject)
}

func (h *AdminHandler) DeleteSubject(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var assignCount int64
	h.db.Model(&models.TeachingAssignment{}).Where("subject_id = ?", id).Count(&assignCount)
	if assignCount > 0 {
		utils.Error(c, http.StatusConflict, "Mata pelajaran tidak dapat dihapus karena masih digunakan pada penugasan guru")
		return
	}

	res := h.db.Delete(&models.Subject{}, id)
	if res.Error != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to delete subject")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "Subject not found")
		return
	}
	utils.Success(c, http.StatusOK, "Subject deleted", nil)
}

// ---------- Teaching Assignments (Penugasan Guru: Class-Subject) ----------

type assignmentRequest struct {
	TeacherID    uint   `json:"teacherId" binding:"required"`
	ClassID      uint   `json:"classId" binding:"required"`
	SubjectID    uint   `json:"subjectId" binding:"required"`
	AcademicYear string `json:"academicYear" binding:"required"`
	Semester     string `json:"semester" binding:"required,oneof=ganjil genap"`
}

func (h *AdminHandler) ListAssignments(c *gin.Context) {
	query := h.db.Model(&models.TeachingAssignment{}).
		Preload("Teacher.GuruProfile").
		Preload("Class.Major").
		Preload("Subject")

	if teacherID := c.Query("teacherId"); teacherID != "" {
		query = query.Where("teacher_id = ?", teacherID)
	}
	if classID := c.Query("classId"); classID != "" {
		query = query.Where("class_id = ?", classID)
	}
	if academicYear := strings.TrimSpace(c.Query("academicYear")); academicYear != "" {
		query = query.Where("academic_year = ?", academicYear)
	}
	if semester := c.Query("semester"); semester != "" {
		query = query.Where("semester = ?", semester)
	}

	var assignments []models.TeachingAssignment
	if err := query.Order("id DESC").Find(&assignments).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch teaching assignments")
		return
	}
	utils.Success(c, http.StatusOK, "Teaching assignments fetched", assignments)
}

func (h *AdminHandler) CreateAssignment(c *gin.Context) {
	var req assignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid assignment payload: "+err.Error())
		return
	}

	var teacher models.User
	if err := h.db.Where("id = ? AND role = ?", req.TeacherID, models.RoleGuru).First(&teacher).Error; err != nil {
		utils.Error(c, http.StatusBadRequest, "Teacher not found or user does not have guru role")
		return
	}

	assignment := models.TeachingAssignment{
		TeacherID:    req.TeacherID,
		ClassID:      req.ClassID,
		SubjectID:    req.SubjectID,
		AcademicYear: strings.TrimSpace(req.AcademicYear),
		Semester:     req.Semester,
	}
	if err := h.db.Create(&assignment).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Teaching assignment already exists or invalid class/subject ID")
		return
	}

	h.db.Preload("Teacher.GuruProfile").Preload("Class.Major").Preload("Subject").First(&assignment, assignment.ID)
	utils.Success(c, http.StatusCreated, "Teaching assignment created", assignment)
}

func (h *AdminHandler) UpdateAssignment(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req assignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid assignment payload: "+err.Error())
		return
	}

	var assignment models.TeachingAssignment
	if err := h.db.First(&assignment, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Teaching assignment not found")
		return
	}

	var teacher models.User
	if err := h.db.Where("id = ? AND role = ?", req.TeacherID, models.RoleGuru).First(&teacher).Error; err != nil {
		utils.Error(c, http.StatusBadRequest, "Teacher not found or user does not have guru role")
		return
	}

	assignment.TeacherID = req.TeacherID
	assignment.ClassID = req.ClassID
	assignment.SubjectID = req.SubjectID
	assignment.AcademicYear = strings.TrimSpace(req.AcademicYear)
	assignment.Semester = req.Semester

	if err := h.db.Save(&assignment).Error; err != nil {
		utils.Error(c, http.StatusConflict, "Teaching assignment already exists or invalid class/subject ID")
		return
	}

	h.db.Preload("Teacher.GuruProfile").Preload("Class.Major").Preload("Subject").First(&assignment, assignment.ID)
	utils.Success(c, http.StatusOK, "Teaching assignment updated", assignment)
}

func (h *AdminHandler) DeleteAssignment(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	res := h.db.Delete(&models.TeachingAssignment{}, id)
	if res.Error != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to delete teaching assignment")
		return
	}
	if res.RowsAffected == 0 {
		utils.Error(c, http.StatusNotFound, "Teaching assignment not found")
		return
	}
	utils.Success(c, http.StatusOK, "Teaching assignment deleted", nil)
}

// ---------- Helpers ----------

func parseUintParam(c *gin.Context, param string) (uint, bool) {
	val, err := strconv.ParseUint(c.Param(param), 10, 64)
	if err != nil || val == 0 {
		utils.Error(c, http.StatusBadRequest, "Invalid ID parameter")
		return 0, false
	}
	return uint(val), true
}

func normalizeOptionalString(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
