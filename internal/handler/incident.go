package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/dto"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/middleware"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/model"
)

// IncidentHandler обробляє CRUD-операції над інцидентами.
type IncidentHandler struct {
	DB *gorm.DB
}

// List godoc
//
//	@Summary		Список інцидентів
//	@Description	Публічний перегляд усіх інцидентів (нові спочатку) з необов'язковими фільтрами.
//	@Tags			incidents
//	@Produce		json
//	@Param			priority	query		string	false	"Фільтр за пріоритетом"	Enums(low, medium, high, critical)
//	@Param			status		query		string	false	"Фільтр за статусом"	Enums(open, in_progress, resolved, closed)
//	@Success		200			{array}		model.Incident
//	@Failure		400			{object}	dto.ValidationErrorResponse
//	@Failure		500			{object}	dto.ErrorResponse
//	@Router			/incidents [get]
func (h *IncidentHandler) List(c *gin.Context) {
	var q dto.ListIncidentsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		respondBindError(c, err)
		return
	}

	tx := h.DB.WithContext(c.Request.Context()).Order("created_at DESC, id DESC")
	if q.Priority != "" {
		tx = tx.Where("priority = ?", q.Priority)
	}
	if q.Status != "" {
		tx = tx.Where("status = ?", q.Status)
	}

	incidents := make([]model.Incident, 0)
	if err := tx.Find(&incidents).Error; err != nil {
		internalError(c, "list incidents", err)
		return
	}
	c.JSON(http.StatusOK, incidents)
}

// Get godoc
//
//	@Summary	Інцидент за ID
//	@Tags		incidents
//	@Produce	json
//	@Param		id	path		int	true	"ID інциденту"	minimum(1)
//	@Success	200	{object}	model.Incident
//	@Failure	400	{object}	dto.ErrorResponse
//	@Failure	404	{object}	dto.ErrorResponse
//	@Failure	500	{object}	dto.ErrorResponse
//	@Router		/incidents/{id} [get]
func (h *IncidentHandler) Get(c *gin.Context) {
	incident, ok := h.load(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, incident)
}

// Create godoc
//
//	@Summary		Створити інцидент
//	@Description	Інцидент прив'язується до автентифікованого інженера (userID з JWT). Статус — open.
//	@Tags			incidents
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			incident	body		dto.CreateIncidentDTO	true	"Дані інциденту"
//	@Success		201			{object}	model.Incident
//	@Failure		400			{object}	dto.ValidationErrorResponse
//	@Failure		401			{object}	dto.ErrorResponse
//	@Failure		500			{object}	dto.ErrorResponse
//	@Router			/incidents [post]
func (h *IncidentHandler) Create(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, dto.ErrorResponse{Error: "Unauthorized access"})
		return
	}

	var in dto.CreateIncidentDTO
	if err := c.ShouldBindJSON(&in); err != nil {
		respondBindError(c, err)
		return
	}

	incident := model.Incident{
		Title:       in.Title,
		Description: in.Description,
		Priority:    in.Priority,
		Status:      model.StatusOpen,
		UserID:      userID,
	}
	if err := h.DB.WithContext(c.Request.Context()).Create(&incident).Error; err != nil {
		internalError(c, "create incident", err)
		return
	}

	c.Header("Location", "/api/v1/incidents/"+strconv.FormatUint(uint64(incident.ID), 10))
	c.JSON(http.StatusCreated, incident)
}

// UpdateStatus godoc
//
//	@Summary		Змінити статус інциденту
//	@Description	Будь-який автентифікований інженер може змінити статус (open → in_progress → resolved → closed).
//	@Tags			incidents
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int					true	"ID інциденту"	minimum(1)
//	@Param			status	body		dto.UpdateStatusDTO	true	"Новий статус"
//	@Success		200		{object}	model.Incident
//	@Failure		400		{object}	dto.ValidationErrorResponse
//	@Failure		401		{object}	dto.ErrorResponse
//	@Failure		404		{object}	dto.ErrorResponse
//	@Failure		500		{object}	dto.ErrorResponse
//	@Router			/incidents/{id}/status [patch]
func (h *IncidentHandler) UpdateStatus(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	var in dto.UpdateStatusDTO
	if err := c.ShouldBindJSON(&in); err != nil {
		respondBindError(c, err)
		return
	}

	db := h.DB.WithContext(c.Request.Context())
	res := db.Model(&model.Incident{}).Where("id = ?", id).Update("status", in.Status)
	if res.Error != nil {
		internalError(c, "update status", res.Error)
		return
	}
	if res.RowsAffected == 0 {
		notFound(c)
		return
	}

	var incident model.Incident
	if err := db.First(&incident, id).Error; err != nil {
		internalError(c, "reload incident", err)
		return
	}
	c.JSON(http.StatusOK, incident)
}

// Delete godoc
//
//	@Summary		Видалити інцидент
//	@Description	Видаляти інцидент може лише інженер, який його створив.
//	@Tags			incidents
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID інциденту"	minimum(1)
//	@Success		204	"No Content"
//	@Failure		400	{object}	dto.ErrorResponse
//	@Failure		401	{object}	dto.ErrorResponse
//	@Failure		403	{object}	dto.ErrorResponse	"Інцидент належить іншому інженеру"
//	@Failure		404	{object}	dto.ErrorResponse
//	@Failure		500	{object}	dto.ErrorResponse
//	@Router			/incidents/{id} [delete]
func (h *IncidentHandler) Delete(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, dto.ErrorResponse{Error: "Unauthorized access"})
		return
	}
	id, ok := parseID(c)
	if !ok {
		return
	}

	// Умова власника — в тому ж DELETE, тож між перевіркою та видаленням немає гонки.
	db := h.DB.WithContext(c.Request.Context())
	res := db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.Incident{})
	if res.Error != nil {
		internalError(c, "delete incident", res.Error)
		return
	}
	if res.RowsAffected == 1 {
		c.Status(http.StatusNoContent)
		return
	}

	// Нічого не видалено: або запису немає, або він чужий.
	var count int64
	if err := db.Model(&model.Incident{}).Where("id = ?", id).Count(&count).Error; err != nil {
		internalError(c, "check incident", err)
		return
	}
	if count == 0 {
		notFound(c)
		return
	}
	c.JSON(http.StatusForbidden, dto.ErrorResponse{Error: "You can delete only your own incidents"})
}

// load знаходить інцидент за :id, сам пише відповідь у разі помилки.
func (h *IncidentHandler) load(c *gin.Context) (model.Incident, bool) {
	var incident model.Incident
	id, ok := parseID(c)
	if !ok {
		return incident, false
	}
	err := h.DB.WithContext(c.Request.Context()).First(&incident, id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		notFound(c)
		return incident, false
	case err != nil:
		internalError(c, "get incident", err)
		return incident, false
	}
	return incident, true
}

func parseID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "Invalid incident id"})
		return 0, false
	}
	return uint(id), true
}

func notFound(c *gin.Context) {
	c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "Incident not found"})
}
