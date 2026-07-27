package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	v1 "passenger/api/user/v1"
	"passenger/internal/data"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	reasonInvalidArgument      = "INVALID_ARGUMENT"
	reasonRealNameVerifyFailed = "REAL_NAME_VERIFY_FAILED"
)

var (
	idCardPattern = regexp.MustCompile(`(^\d{15}$)|(^\d{17}[\dXx]$)`)
	phonePattern  = regexp.MustCompile(`^1[3-9]\d{9}$`)
)

// UserService handles passenger user business logic.
type UserService struct {
	repo     data.UserRepo
	verifier data.RealNameVerifier
	log      *log.Helper
}

// NewUserService creates a passenger user service.
func NewUserService(repo data.UserRepo, verifier data.RealNameVerifier, logger log.Logger) *UserService {
	return &UserService{
		repo:     repo,
		verifier: verifier,
		log:      log.NewHelper(logger),
	}
}

// GetRealNameStatus returns the passenger real-name status with sensitive data masked.
func (s *UserService) GetRealNameStatus(ctx context.Context, req *v1.GetRealNameStatusRequest) (*v1.GetRealNameStatusReply, error) {
	passengerID := strings.TrimSpace(req.GetPassengerId())
	if passengerID == "" {
		return nil, errors.BadRequest(reasonInvalidArgument, "passenger_id is required")
	}
	record, err := s.repo.FindRealName(ctx, passengerID)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return &v1.GetRealNameStatusReply{
			PassengerId: passengerID,
			Status:      v1.RealNameStatus_REAL_NAME_STATUS_UNVERIFIED,
		}, nil
	}
	return &v1.GetRealNameStatusReply{
		PassengerId:  record.PassengerID,
		RealName:     maskRealName(record.RealName),
		IdCardNo:     maskIDCard(record.IDCardNo),
		Status:       toPBStatus(record.Status),
		RejectReason: record.RejectReason,
		VerifiedAt:   toTimestamp(record.VerifiedAt),
	}, nil
}

// SubmitRealName verifies and saves passenger real-name information.
func (s *UserService) SubmitRealName(ctx context.Context, req *v1.SubmitRealNameRequest) (*v1.SubmitRealNameReply, error) {
	passengerID, realName, idCardNo, phone, err := s.normalizeSubmitRequest(req)
	if err != nil {
		return nil, err
	}

	matched, message, err := s.verifier.Verify(ctx, realName, idCardNo)
	if err != nil {
		return nil, errors.BadRequest(reasonRealNameVerifyFailed, err.Error())
	}
	if !matched {
		record := &data.PassengerRealName{
			PassengerID:  passengerID,
			RealName:     realName,
			IDCardNo:     idCardNo,
			Status:       data.RealNameStatusRejected,
			RejectReason: firstNonEmpty(message, "real name and id card do not match"),
		}
		if _, saveErr := s.repo.SaveRealName(ctx, record); saveErr != nil {
			return nil, saveErr
		}
		return &v1.SubmitRealNameReply{
			PassengerId: passengerID,
			Status:      v1.RealNameStatus_REAL_NAME_STATUS_REJECTED,
			Message:     record.RejectReason,
		}, nil
	}

	now := time.Now()
	record := &data.PassengerRealName{
		PassengerID: passengerID,
		RealName:    realName,
		IDCardNo:    idCardNo,
		Status:      data.RealNameStatusVerified,
		VerifiedAt:  &now,
	}
	if _, err := s.repo.SaveRealName(ctx, record); err != nil {
		return nil, err
	}
	s.log.Infof("passenger real name verified: passenger_id=%s phone=%s", passengerID, phone)
	return &v1.SubmitRealNameReply{
		PassengerId: passengerID,
		Status:      v1.RealNameStatus_REAL_NAME_STATUS_VERIFIED,
		Message:     firstNonEmpty(message, "real name verified"),
		VerifiedAt:  timestamppb.New(now),
	}, nil
}

func (s *UserService) normalizeSubmitRequest(req *v1.SubmitRealNameRequest) (string, string, string, string, error) {
	passengerID := strings.TrimSpace(req.GetPassengerId())
	realName := strings.TrimSpace(req.GetRealName())
	idCardNo := strings.ToUpper(strings.TrimSpace(req.GetIdCardNo()))
	phone := strings.TrimSpace(req.GetPhone())
	if passengerID == "" {
		return "", "", "", "", errors.BadRequest(reasonInvalidArgument, "passenger_id is required")
	}
	if realName == "" {
		return "", "", "", "", errors.BadRequest(reasonInvalidArgument, "real_name is required")
	}
	if !idCardPattern.MatchString(idCardNo) {
		return "", "", "", "", errors.BadRequest(reasonInvalidArgument, "id_card_no format is invalid")
	}
	if phone != "" && !phonePattern.MatchString(phone) {
		return "", "", "", "", errors.BadRequest(reasonInvalidArgument, "phone format is invalid")
	}
	return passengerID, realName, idCardNo, phone, nil
}

func toPBStatus(status data.RealNameStatus) v1.RealNameStatus {
	switch status {
	case data.RealNameStatusPending:
		return v1.RealNameStatus_REAL_NAME_STATUS_PENDING
	case data.RealNameStatusVerified:
		return v1.RealNameStatus_REAL_NAME_STATUS_VERIFIED
	case data.RealNameStatusRejected:
		return v1.RealNameStatus_REAL_NAME_STATUS_REJECTED
	default:
		return v1.RealNameStatus_REAL_NAME_STATUS_UNVERIFIED
	}
}

func toTimestamp(value *time.Time) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}
	return timestamppb.New(*value)
}

func maskRealName(value string) string {
	runes := []rune(value)
	if len(runes) <= 1 {
		return value
	}
	return string(runes[:1]) + strings.Repeat("*", len(runes)-1)
}

func maskIDCard(value string) string {
	if len(value) <= 8 {
		return strings.Repeat("*", len(value))
	}
	return value[:4] + strings.Repeat("*", len(value)-8) + value[len(value)-4:]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
