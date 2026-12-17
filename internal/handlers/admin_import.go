package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func (h *AdminHandler) DownloadUserImportTemplate(c *gin.Context) {
	role := c.DefaultQuery("role", "siswa")
	if role != "guru" && role != "siswa" {
		utils.Error(c, http.StatusBadRequest, "Role template harus guru atau siswa")
		return
	}

	f := excelize.NewFile()
	defer f.Close()

	sheet := f.GetSheetName(0)
	if role == "guru" {
		_ = f.SetSheetRow(sheet, "A1", &[]string{"name", "email", "password", "nip", "specialization", "phone"})
		_ = f.SetSheetRow(sheet, "A2", &[]string{"Budi Santoso", "budi@lms.sch.id", "guru123", "198501012010011001", "Matematika", "081234567890"})
	} else {
		_ = f.SetSheetRow(sheet, "A1", &[]string{"name", "email", "password", "nisn", "className", "phone", "parentPhone"})
		_ = f.SetSheetRow(sheet, "A2", &[]string{"Andi Pratama", "andi@lms.sch.id", "siswa123", "0051234567", "XI RPL 1", "081234567891", "081234567892"})
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to generate Excel template")
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=template_import_%s.xlsx", role))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

type importFailure struct {
	Row    int    `json:"row"`
	Email  string `json:"email"`
	Reason string `json:"reason"`
}

func (h *AdminHandler) ImportUsers(c *gin.Context) {
	roleStr := strings.TrimSpace(c.PostForm("role"))
	if roleStr != string(models.RoleGuru) && roleStr != string(models.RoleSiswa) {
		utils.Error(c, http.StatusBadRequest, "Role import harus guru atau siswa")
		return
	}
	targetRole := models.UserRole(roleStr)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "File Excel (.xlsx) atau CSV wajib diunggah")
		return
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext != ".xlsx" && ext != ".csv" {
		utils.Error(c, http.StatusBadRequest, "Format file harus .xlsx atau .csv")
		return
	}

	src, err := fileHeader.Open()
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to open uploaded file")
		return
	}
	defer src.Close()

	var rows [][]string
	if ext == ".csv" {
		reader := csv.NewReader(src)
		rows, err = reader.ReadAll()
		if err != nil {
			utils.Error(c, http.StatusBadRequest, "Failed to parse CSV file: "+err.Error())
			return
		}
	} else {
		xl, err := excelize.OpenReader(src)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, "Failed to parse Excel file: "+err.Error())
			return
		}
		defer xl.Close()

		sheetName := xl.GetSheetName(0)
		rows, err = xl.GetRows(sheetName)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, "Failed to read Excel rows: "+err.Error())
			return
		}
	}

	if len(rows) <= 1 {
		utils.Error(c, http.StatusBadRequest, "File kosong atau hanya berisi header")
		return
	}

	// Preload classes for student className lookup
	classMap := make(map[string]uint)
	if targetRole == models.RoleSiswa {
		var classes []models.Class
		h.db.Find(&classes)
		for _, cls := range classes {
			classMap[strings.ToLower(strings.TrimSpace(cls.Name))] = cls.ID
		}
	}

	createdCount := 0
	totalRows := 0
	failures := make([]importFailure, 0)

	for i := 1; i < len(rows); i++ {
		rowNum := i + 1
		row := rows[i]
		name := cellAt(row, 0)
		email := strings.ToLower(cellAt(row, 1))
		password := cellAt(row, 2)

		if name == "" && email == "" {
			continue
		}
		totalRows++

		if name == "" || email == "" {
			failures = append(failures, importFailure{
				Row:    rowNum,
				Email:  email,
				Reason: "Nama dan email wajib diisi",
			})
			continue
		}

		if password == "" {
			password = "123456"
		}
		if len(password) < 6 {
			failures = append(failures, importFailure{
				Row:    rowNum,
				Email:  email,
				Reason: "Password minimal 6 karakter",
			})
			continue
		}

		var classID *uint
		if targetRole == models.RoleSiswa {
			className := cellAt(row, 4)
			if className != "" {
				cid, ok := classMap[strings.ToLower(className)]
				if !ok {
					failures = append(failures, importFailure{
						Row:    rowNum,
						Email:  email,
						Reason: fmt.Sprintf("Kelas %q tidak ditemukan", className),
					})
					continue
				}
				classID = &cid
			}
		}

		hash, err := utils.HashPassword(password)
		if err != nil {
			failures = append(failures, importFailure{
				Row:    rowNum,
				Email:  email,
				Reason: "Gagal memproses password",
			})
			continue
		}

		user := models.User{
			Name:         name,
			Email:        email,
			PasswordHash: hash,
			Role:         targetRole,
			IsActive:     true,
		}

		txErr := h.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&user).Error; err != nil {
				return err
			}
			if targetRole == models.RoleGuru {
				nipVal := cellAt(row, 3)
				var nipPtr *string
				if nipVal != "" {
					nipPtr = &nipVal
				}
				profile := models.GuruProfile{
					UserID:         user.ID,
					NIP:            nipPtr,
					Specialization: cellAt(row, 4),
					Phone:          cellAt(row, 5),
				}
				return tx.Create(&profile).Error
			}

			nisnVal := cellAt(row, 3)
			var nisnPtr *string
			if nisnVal != "" {
				nisnPtr = &nisnVal
			}
			profile := models.SiswaProfile{
				UserID:      user.ID,
				NISN:        nisnPtr,
				ClassID:     classID,
				Phone:       cellAt(row, 5),
				ParentPhone: cellAt(row, 6),
			}
			return tx.Create(&profile).Error
		})

		if txErr != nil {
			failures = append(failures, importFailure{
				Row:    rowNum,
				Email:  email,
				Reason: "Email / NIP / NISN sudah terdaftar",
			})
			continue
		}

		createdCount++
	}

	utils.Success(c, http.StatusOK, "Import selesai diproses", gin.H{
		"totalRows":    totalRows,
		"createdCount": createdCount,
		"failedCount":  len(failures),
		"failed":       failures,
	})
}

func cellAt(row []string, idx int) string {
	if idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}
