package models

import "time"

type UserRole string

const (
	RoleAdmin     UserRole = "admin"
	RoleGuru      UserRole = "guru"
	RoleSiswa     UserRole = "siswa"
	RoleKurikulum UserRole = "kurikulum"
	RoleKepsek    UserRole = "kepsek"
)

// IsValid checks whether the role is one of the supported LMS roles.
func (r UserRole) IsValid() bool {
	switch r {
	case RoleAdmin, RoleGuru, RoleSiswa, RoleKurikulum, RoleKepsek:
		return true
	default:
		return false
	}
}

type User struct {
	ID           uint          `gorm:"primaryKey" json:"id"`
	Name         string        `gorm:"type:varchar(120);not null" json:"name"`
	Email        string        `gorm:"type:varchar(150);uniqueIndex;not null" json:"email"`
	PasswordHash string        `gorm:"type:varchar(255);not null" json:"-"`
	Role         UserRole      `gorm:"type:enum('admin','guru','siswa','kurikulum','kepsek');not null;index" json:"role"`
	IsActive     bool          `gorm:"default:true;not null" json:"isActive"`
	GuruProfile  *GuruProfile  `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"guruProfile,omitempty"`
	SiswaProfile *SiswaProfile `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"siswaProfile,omitempty"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

type GuruProfile struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	UserID         uint      `gorm:"uniqueIndex;not null" json:"userId"`
	NIP            *string   `gorm:"type:varchar(50);uniqueIndex" json:"nip"`
	Phone          string    `gorm:"type:varchar(30)" json:"phone"`
	Specialization string    `gorm:"type:varchar(120)" json:"specialization"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Major struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"type:varchar(20);uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"type:varchar(120);not null" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Class struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	Name              string    `gorm:"type:varchar(80);not null;uniqueIndex:idx_class_year" json:"name"`
	GradeLevel        string    `gorm:"type:enum('10','11','12');not null" json:"gradeLevel"`
	MajorID           uint      `gorm:"not null;index" json:"majorId"`
	Major             *Major    `gorm:"foreignKey:MajorID;constraint:OnDelete:RESTRICT" json:"major,omitempty"`
	AcademicYear      string    `gorm:"type:varchar(20);not null;uniqueIndex:idx_class_year" json:"academicYear"`
	HomeroomTeacherID *uint     `gorm:"index" json:"homeroomTeacherId"`
	HomeroomTeacher   *User     `gorm:"foreignKey:HomeroomTeacherID;constraint:OnDelete:SET NULL" json:"homeroomTeacher,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type SiswaProfile struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"uniqueIndex;not null" json:"userId"`
	NISN        *string   `gorm:"type:varchar(50);uniqueIndex" json:"nisn"`
	ClassID     *uint     `gorm:"index" json:"classId"`
	Class       *Class    `gorm:"foreignKey:ClassID;constraint:OnDelete:SET NULL" json:"class,omitempty"`
	Phone       string    `gorm:"type:varchar(30)" json:"phone"`
	ParentPhone string    `gorm:"type:varchar(30)" json:"parentPhone"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Subject struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"type:varchar(20);uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"type:varchar(120);not null" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type TeachingAssignment struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	TeacherID    uint      `gorm:"not null;uniqueIndex:idx_teaching_unique" json:"teacherId"`
	Teacher      *User     `gorm:"foreignKey:TeacherID;constraint:OnDelete:CASCADE" json:"teacher,omitempty"`
	ClassID      uint      `gorm:"not null;uniqueIndex:idx_teaching_unique" json:"classId"`
	Class        *Class    `gorm:"foreignKey:ClassID;constraint:OnDelete:CASCADE" json:"class,omitempty"`
	SubjectID    uint      `gorm:"not null;uniqueIndex:idx_teaching_unique" json:"subjectId"`
	Subject      *Subject  `gorm:"foreignKey:SubjectID;constraint:OnDelete:CASCADE" json:"subject,omitempty"`
	AcademicYear string    `gorm:"type:varchar(20);not null;uniqueIndex:idx_teaching_unique" json:"academicYear"`
	Semester     string    `gorm:"type:enum('ganjil','genap');not null;uniqueIndex:idx_teaching_unique" json:"semester"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Material struct {
	ID             uint                `gorm:"primaryKey" json:"id"`
	AssignmentID   uint                `gorm:"not null;index" json:"assignmentId"`
	Assignment     *TeachingAssignment `gorm:"foreignKey:AssignmentID;constraint:OnDelete:CASCADE" json:"assignment,omitempty"`
	Title          string              `gorm:"type:varchar(200);not null" json:"title"`
	Content        string              `gorm:"type:longtext" json:"content"`
	AttachmentName string              `gorm:"type:varchar(255)" json:"attachmentName"`
	AttachmentURL  string              `gorm:"type:varchar(500)" json:"attachmentUrl"`
	IsPublished    bool                `gorm:"default:true;not null" json:"isPublished"`
	CreatedBy      uint                `gorm:"not null;index" json:"createdBy"`
	CreatedAt      time.Time           `json:"createdAt"`
	UpdatedAt      time.Time           `json:"updatedAt"`
}

type AssessmentType string

const (
	AssessmentAssignment AssessmentType = "assignment"
	AssessmentQuiz       AssessmentType = "quiz"
	AssessmentExam       AssessmentType = "exam"
)

type Assessment struct {
	ID              uint                `gorm:"primaryKey" json:"id"`
	AssignmentID    uint                `gorm:"not null;index" json:"assignmentId"`
	Assignment      *TeachingAssignment `gorm:"foreignKey:AssignmentID;constraint:OnDelete:CASCADE" json:"assignment,omitempty"`
	Type            AssessmentType      `gorm:"type:enum('assignment','quiz','exam');not null" json:"type"`
	Title           string              `gorm:"type:varchar(200);not null" json:"title"`
	Description     string              `gorm:"type:text" json:"description"`
	DueDate         *time.Time          `json:"dueDate"`
	DurationMinutes *int                `json:"durationMinutes"`
	MaxScore        int                 `gorm:"default:100;not null" json:"maxScore"`
	IsPublished     bool                `gorm:"default:true;not null" json:"isPublished"`
	CreatedBy       uint                `gorm:"not null;index" json:"createdBy"`
	Questions       []Question          `gorm:"foreignKey:AssessmentID;constraint:OnDelete:CASCADE" json:"questions,omitempty"`
	CreatedAt       time.Time           `json:"createdAt"`
	UpdatedAt       time.Time           `json:"updatedAt"`
}

type QuestionType string

const (
	QuestionMCQ   QuestionType = "mcq"
	QuestionEssay QuestionType = "essay"
)

type Question struct {
	ID                 uint         `gorm:"primaryKey" json:"id"`
	AssessmentID       uint         `gorm:"not null;index" json:"assessmentId"`
	QuestionText       string       `gorm:"type:text;not null" json:"questionText"`
	QuestionType       QuestionType `gorm:"type:enum('mcq','essay');not null" json:"questionType"`
	OptionsJSON        string       `gorm:"type:text" json:"optionsJson"`
	CorrectOptionIndex *int         `json:"correctOptionIndex"`
	Points             int          `gorm:"default:10;not null" json:"points"`
	OrderIndex         int          `gorm:"default:0;not null" json:"orderIndex"`
	CreatedAt          time.Time    `json:"createdAt"`
	UpdatedAt          time.Time    `json:"updatedAt"`
}

type SubmissionStatus string

const (
	SubmissionSubmitted SubmissionStatus = "submitted"
	SubmissionGraded    SubmissionStatus = "graded"
	SubmissionLate      SubmissionStatus = "late"
)

type Submission struct {
	ID             uint               `gorm:"primaryKey" json:"id"`
	AssessmentID   uint               `gorm:"not null;uniqueIndex:idx_submission_unique" json:"assessmentId"`
	Assessment     *Assessment        `gorm:"foreignKey:AssessmentID;constraint:OnDelete:CASCADE" json:"assessment,omitempty"`
	StudentID      uint               `gorm:"not null;uniqueIndex:idx_submission_unique" json:"studentId"`
	Student        *User              `gorm:"foreignKey:StudentID;constraint:OnDelete:CASCADE" json:"student,omitempty"`
	TextAnswer     string             `gorm:"type:longtext" json:"textAnswer"`
	AttachmentName string             `gorm:"type:varchar(255)" json:"attachmentName"`
	AttachmentURL  string             `gorm:"type:varchar(500)" json:"attachmentUrl"`
	Score          *float64           `json:"score"`
	Feedback       string             `gorm:"type:text" json:"feedback"`
	Status         SubmissionStatus   `gorm:"type:enum('submitted','graded','late');default:'submitted';not null" json:"status"`
	SubmittedAt    *time.Time         `json:"submittedAt"`
	GradedBy       *uint              `json:"gradedBy"`
	GradedAt       *time.Time         `json:"gradedAt"`
	Answers        []SubmissionAnswer `gorm:"foreignKey:SubmissionID;constraint:OnDelete:CASCADE" json:"answers,omitempty"`
	CreatedAt      time.Time          `json:"createdAt"`
	UpdatedAt      time.Time          `json:"updatedAt"`
}

type SubmissionAnswer struct {
	ID                  uint      `gorm:"primaryKey" json:"id"`
	SubmissionID        uint      `gorm:"not null;index" json:"submissionId"`
	QuestionID          uint      `gorm:"not null;index" json:"questionId"`
	SelectedOptionIndex *int      `json:"selectedOptionIndex"`
	EssayText           string    `gorm:"type:text" json:"essayText"`
	EarnedPoints        *float64  `json:"earnedPoints"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}
