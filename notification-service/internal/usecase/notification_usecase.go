package usecase

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/notification-service/internal/entity"
	"github.com/femas66/notification-service/internal/gateway/auth"
	"github.com/femas66/notification-service/internal/gateway/messaging"
	"github.com/femas66/notification-service/internal/gateway/sender"
	"github.com/femas66/notification-service/internal/model"
	"github.com/femas66/notification-service/internal/model/converter"
	"github.com/femas66/notification-service/internal/repository"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// NotificationUseCase manages notification dispatch, event processing, and user inbox operations.
type NotificationUseCase struct {
	DB                     *gorm.DB
	Log                    *logrus.Logger
	Validate               *validator.Validate
	NotificationRepository *repository.NotificationRepository
	UserContactRepository  *repository.UserContactRepository
	UnreadCacheRepository  *repository.UnreadCacheRepository
	EmailSender            *sender.EmailSender
	AuthGateway            *auth.AuthGateway
	NotificationProducer   *messaging.NotificationProducer
}

// NewNotificationUseCase constructs a NotificationUseCase.
func NewNotificationUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	notificationRepo *repository.NotificationRepository,
	contactRepo *repository.UserContactRepository,
	unreadCache *repository.UnreadCacheRepository,
	emailSender *sender.EmailSender,
	authGateway *auth.AuthGateway,
	producer *messaging.NotificationProducer,
) *NotificationUseCase {
	return &NotificationUseCase{
		DB:                     db,
		Log:                    logger,
		Validate:               validate,
		NotificationRepository: notificationRepo,
		UserContactRepository:  contactRepo,
		UnreadCacheRepository:  unreadCache,
		EmailSender:            emailSender,
		AuthGateway:            authGateway,
		NotificationProducer:   producer,
	}
}

func (c *NotificationUseCase) Send(ctx context.Context, request *model.SendNotificationRequest) (*model.NotificationResponse, error) {
	request.Channel = strings.ToLower(strings.TrimSpace(request.Channel))
	request.Type = strings.TrimSpace(request.Type)
	if request.Type == "" {
		request.Type = entity.TypeSystemBroadcast
	}
	request.Title = strings.TrimSpace(request.Title)
	request.Message = strings.TrimSpace(request.Message)
	request.RecipientEmail = strings.ToLower(strings.TrimSpace(request.RecipientEmail))

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid send notification request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	userID, err := uuid.Parse(request.UserID)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid user_id format")
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	email := request.RecipientEmail
	if request.Channel == entity.ChannelEmail && email == "" {
		contact := c.resolveContact(ctx, tx, userID.String())
		if contact != nil {
			email = contact.Email
		}
		if email == "" {
			return nil, fiber.NewError(fiber.StatusBadRequest, "recipient_email is required when user email is unknown")
		}
	}

	notif := &entity.Notification{
		ID:             uuid.New(),
		UserID:         userID,
		RecipientEmail: email,
		Channel:        request.Channel,
		Type:           request.Type,
		Title:          request.Title,
		Message:        request.Message,
		ReferenceID:    request.ReferenceID,
		Status:         entity.StatusPending,
	}

	if err := c.deliverAndSave(ctx, tx, notif); err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	c.UnreadCacheRepository.Delete(ctx, userID.String())
	c.emitOutcome(ctx, notif)

	res := converter.ToNotificationResponse(notif)
	return &res, nil
}

func (c *NotificationUseCase) List(ctx context.Context, actorID, actorRole string, query *model.ListNotificationsQuery, adminScope bool) ([]model.NotificationResponse, *model.PageMetadata, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	query.Channel = strings.ToLower(strings.TrimSpace(query.Channel))
	query.Status = strings.ToLower(strings.TrimSpace(query.Status))
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size < 1 {
		query.Size = 10
	}
	if query.Size > 100 {
		query.Size = 100
	}

	if err := c.Validate.Struct(query); err != nil {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	targetUserID := actorID
	if adminScope && actorRole == jwt.RoleAdmin {
		targetUserID = strings.TrimSpace(query.UserID)
	}

	list, total, err := c.NotificationRepository.Search(tx, &repository.NotificationListFilter{
		Page:    query.Page,
		Size:    query.Size,
		UserID:  targetUserID,
		Channel: query.Channel,
		Type:    query.Type,
		Status:  query.Status,
		IsRead:  query.IsRead,
	})
	if err != nil {
		return nil, nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return nil, nil, fiber.ErrInternalServerError
	}

	paging := &model.PageMetadata{
		Page:      query.Page,
		Size:      query.Size,
		TotalItem: total,
		TotalPage: int64(math.Ceil(float64(total) / float64(query.Size))),
	}

	return converter.ToNotificationResponses(list), paging, nil
}

func (c *NotificationUseCase) UnreadCount(ctx context.Context, userIDStr string) (*model.UnreadCountResponse, error) {
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	if cached, ok := c.UnreadCacheRepository.Get(ctx, userID.String()); ok {
		return &model.UnreadCountResponse{UnreadCount: cached}, nil
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	count, err := c.NotificationRepository.CountUnreadInApp(tx, userID)
	if err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	c.UnreadCacheRepository.Set(ctx, userID.String(), count)
	return &model.UnreadCountResponse{UnreadCount: count}, nil
}

func (c *NotificationUseCase) MarkAsRead(ctx context.Context, actorID, actorRole, notificationIDStr string) (*model.NotificationResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	notifID, err := uuid.Parse(notificationIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid notification id format")
	}

	notif := new(entity.Notification)
	if err := c.NotificationRepository.FindById(tx, notif, notifID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "notification not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && notif.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to update this notification")
	}

	if !notif.IsRead {
		now := time.Now().UTC()
		notif.IsRead = true
		notif.ReadAt = &now
		if err := c.NotificationRepository.Update(tx, notif); err != nil {
			return nil, fiber.ErrInternalServerError
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	c.UnreadCacheRepository.Delete(ctx, notif.UserID.String())
	res := converter.ToNotificationResponse(notif)
	return &res, nil
}

func (c *NotificationUseCase) MarkAllAsRead(ctx context.Context, userIDStr string) error {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	if err := c.NotificationRepository.MarkAllRead(tx, userID, time.Now().UTC()); err != nil {
		return fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return fiber.ErrInternalServerError
	}

	c.UnreadCacheRepository.Delete(ctx, userID.String())
	return nil
}

func (c *NotificationUseCase) Delete(ctx context.Context, actorID, actorRole, notificationIDStr string) error {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	notifID, err := uuid.Parse(notificationIDStr)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid notification id format")
	}

	notif := new(entity.Notification)
	if err := c.NotificationRepository.FindById(tx, notif, notifID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "notification not found")
		}
		return fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && notif.UserID.String() != actorID {
		return fiber.NewError(fiber.StatusForbidden, "insufficient permissions to delete this notification")
	}

	if err := c.NotificationRepository.Delete(tx, notif); err != nil {
		return fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return fiber.ErrInternalServerError
	}

	c.UnreadCacheRepository.Delete(ctx, notif.UserID.String())
	return nil
}

// ProcessUserEvent syncs user contacts and sends welcome notifications on registration.
func (c *NotificationUseCase) ProcessUserEvent(ctx context.Context, event *model.UserEvent) error {
	if event == nil || event.UserID == "" {
		return fmt.Errorf("missing user_id in user event")
	}

	userID, err := uuid.Parse(event.UserID)
	if err != nil {
		return fmt.Errorf("invalid user_id in user event: %w", err)
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	updatedAt := event.OccurredAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	switch event.EventType {
	case model.EventTypeUserRegistered, model.EventTypeUserCreated, model.EventTypeUserUpdated:
		if err := c.UserContactRepository.Upsert(tx, &entity.UserContact{
			UserID:    event.UserID,
			Email:     strings.ToLower(strings.TrimSpace(event.Email)),
			Name:      strings.TrimSpace(event.Name),
			Role:      event.Role,
			IsActive:  event.IsActive,
			UpdatedAt: updatedAt,
		}); err != nil {
			return fmt.Errorf("upsert user contact: %w", err)
		}
	case model.EventTypeUserDeleted:
		if err := c.UserContactRepository.DeleteByUserID(tx, event.UserID); err != nil {
			return fmt.Errorf("deactivate user contact: %w", err)
		}
	default:
		return nil
	}

	var dispatched []*entity.Notification
	if event.EventType == model.EventTypeUserRegistered {
		name := strings.TrimSpace(event.Name)
		if name == "" {
			name = "Pelanggan"
		}
		title := "Selamat Datang di Mini E-Commerce!"
		msg := fmt.Sprintf("Halo %s, akun Anda berhasil terdaftar. Selamat berbelanja!", name)

		dispatched, err = c.dispatchMultiChannel(ctx, tx, userID, strings.ToLower(strings.TrimSpace(event.Email)), entity.TypeWelcome, title, msg, event.UserID, event.EventID)
		if err != nil {
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("commit user event tx: %w", err)
	}

	c.UnreadCacheRepository.Delete(ctx, userID.String())
	for _, n := range dispatched {
		c.emitOutcome(ctx, n)
	}
	return nil
}

// ProcessOrderEvent creates in-app and email notifications for order/payment events.
func (c *NotificationUseCase) ProcessOrderEvent(ctx context.Context, event *model.OrderEvent) error {
	if event == nil || event.UserID == "" || event.OrderID == "" {
		return fmt.Errorf("missing user_id or order_id in order event")
	}

	userID, err := uuid.Parse(event.UserID)
	if err != nil {
		return fmt.Errorf("invalid user_id in order event: %w", err)
	}

	notifType, title, message, ok := buildOrderNotificationCopy(event)
	if !ok {
		return nil
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	var email string
	if contact := c.resolveContact(ctx, tx, userID.String()); contact != nil {
		email = contact.Email
	}

	dispatched, err := c.dispatchMultiChannel(ctx, tx, userID, email, notifType, title, message, event.OrderID, event.EventID)
	if err != nil {
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("commit order event tx: %w", err)
	}

	c.UnreadCacheRepository.Delete(ctx, userID.String())
	for _, n := range dispatched {
		c.emitOutcome(ctx, n)
	}
	return nil
}

func (c *NotificationUseCase) dispatchMultiChannel(
	ctx context.Context,
	tx *gorm.DB,
	userID uuid.UUID,
	email, notifType, title, message, referenceID, sourceEventID string,
) ([]*entity.Notification, error) {
	channels := []string{entity.ChannelInApp}
	if strings.TrimSpace(email) != "" {
		channels = append(channels, entity.ChannelEmail)
	}

	dispatched := make([]*entity.Notification, 0, len(channels))
	for _, ch := range channels {
		exists, err := c.NotificationRepository.ExistsBySourceEventAndChannel(tx, sourceEventID, ch)
		if err != nil {
			return nil, fmt.Errorf("check notification idempotency: %w", err)
		}
		if exists {
			continue
		}

		notif := &entity.Notification{
			ID:             uuid.New(),
			UserID:         userID,
			RecipientEmail: email,
			Channel:        ch,
			Type:           notifType,
			Title:          title,
			Message:        message,
			ReferenceID:    referenceID,
			SourceEventID:  sourceEventID,
			Status:         entity.StatusPending,
		}
		if err := c.deliverAndSave(ctx, tx, notif); err != nil {
			return nil, err
		}
		dispatched = append(dispatched, notif)
	}

	return dispatched, nil
}

func (c *NotificationUseCase) deliverAndSave(ctx context.Context, tx *gorm.DB, notif *entity.Notification) error {
	now := time.Now().UTC()
	switch notif.Channel {
	case entity.ChannelInApp:
		notif.Status = entity.StatusSent
		notif.SentAt = &now
	case entity.ChannelEmail:
		if err := c.EmailSender.Send(ctx, notif.RecipientEmail, notif.Title, notif.Message); err != nil {
			notif.Status = entity.StatusFailed
			notif.ErrorMessage = err.Error()
		} else {
			notif.Status = entity.StatusSent
			notif.SentAt = &now
		}
	}
	return c.NotificationRepository.Create(tx, notif)
}

func (c *NotificationUseCase) resolveContact(ctx context.Context, tx *gorm.DB, userID string) *entity.UserContact {
	contact := new(entity.UserContact)
	if err := c.UserContactRepository.FindByUserID(tx, contact, userID); err == nil {
		return contact
	}

	if c.AuthGateway != nil {
		fetched, err := c.AuthGateway.GetUserContact(ctx, userID)
		if err == nil && fetched != nil && fetched.Email != "" {
			_ = c.UserContactRepository.Upsert(tx, fetched)
			return fetched
		}
	}

	return nil
}

func (c *NotificationUseCase) emitOutcome(ctx context.Context, n *entity.Notification) {
	if c.NotificationProducer == nil || n == nil {
		return
	}
	if n.Status == entity.StatusFailed {
		c.NotificationProducer.SendNotificationEvent(ctx, model.EventTypeNotificationFailed, n)
		return
	}
	c.NotificationProducer.SendNotificationEvent(ctx, model.EventTypeNotificationSent, n)
}

func buildOrderNotificationCopy(event *model.OrderEvent) (notifType, title, message string, ok bool) {
	orderLabel := event.OrderNumber
	if orderLabel == "" {
		orderLabel = event.OrderID
	}

	switch event.EventType {
	case model.EventTypeOrderCreated:
		return entity.TypeOrderCreated,
			"Pesanan Berhasil Dibuat",
			fmt.Sprintf("Pesanan %s sebesar Rp %d menunggu pembayaran.", orderLabel, event.TotalAmount),
			true
	case model.EventTypeOrderPaid:
		return entity.TypeOrderPaid,
			"Pembayaran Diterima",
			fmt.Sprintf("Pembayaran untuk pesanan %s sebesar Rp %d telah dikonfirmasi.", orderLabel, event.TotalAmount),
			true
	case model.EventTypeOrderCompleted:
		return entity.TypeOrderCompleted,
			"Pesanan Selesai",
			fmt.Sprintf("Pesanan %s telah selesai. Anda kini dapat memberikan ulasan produk.", orderLabel),
			true
	case model.EventTypeOrderCancelled:
		return entity.TypeOrderCancelled,
			"Pesanan Dibatalkan",
			fmt.Sprintf("Pesanan %s telah dibatalkan.", orderLabel),
			true
	case model.EventTypePaymentFailed:
		return entity.TypePaymentFailed,
			"Pembayaran Gagal",
			fmt.Sprintf("Pembayaran untuk pesanan %s gagal. Silakan coba metode pembayaran lain.", orderLabel),
			true
	case model.EventTypePaymentExpired:
		return entity.TypePaymentExpired,
			"Pembayaran Kedaluwarsa",
			fmt.Sprintf("Batas waktu pembayaran untuk pesanan %s telah habis.", orderLabel),
			true
	default:
		return "", "", "", false
	}
}
