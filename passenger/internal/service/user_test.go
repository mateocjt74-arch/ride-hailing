package service

import (
	"context"
	"io"
	"testing"

	v1 "passenger/api/user/v1"
	"passenger/internal/conf"
	"passenger/internal/data"

	"github.com/go-kratos/kratos/v2/log"
)

type fakeRealNameVerifier struct {
	matched bool
	message string
	err     error
}

func (v fakeRealNameVerifier) Verify(ctx context.Context, realName string, idCardNo string) (bool, string, error) {
	return v.matched, v.message, v.err
}

func newTestUserService(t *testing.T, verifier data.RealNameVerifier) *UserService {
	t.Helper()
	logger := log.NewStdLogger(io.Discard)
	dataIns, cleanup, err := data.NewData(&conf.Data{
		RealNameVerifier: &conf.Data_RealNameVerifier{
			EncryptionKey: "test-real-name-key",
		},
	})
	if err != nil {
		t.Fatalf("NewData() error = %v", err)
	}
	t.Cleanup(cleanup)
	return NewUserService(data.NewUserRepo(dataIns, logger), verifier, logger)
}

func TestGetRealNameStatus_Unverified(t *testing.T) {
	service := newTestUserService(t, fakeRealNameVerifier{matched: true})

	got, err := service.GetRealNameStatus(context.Background(), &v1.GetRealNameStatusRequest{
		PassengerId: "passenger-1",
	})
	if err != nil {
		t.Fatalf("GetRealNameStatus() error = %v", err)
	}
	if got.GetStatus() != v1.RealNameStatus_REAL_NAME_STATUS_UNVERIFIED {
		t.Fatalf("status = %v, want %v", got.GetStatus(), v1.RealNameStatus_REAL_NAME_STATUS_UNVERIFIED)
	}
}

func TestSubmitRealName_VerifiedAndMasked(t *testing.T) {
	service := newTestUserService(t, fakeRealNameVerifier{matched: true, message: "ok"})

	reply, err := service.SubmitRealName(context.Background(), &v1.SubmitRealNameRequest{
		PassengerId: "passenger-1",
		RealName:    "张三",
		IdCardNo:    "110101199003071234",
		Phone:       "13800138000",
	})
	if err != nil {
		t.Fatalf("SubmitRealName() error = %v", err)
	}
	if reply.GetStatus() != v1.RealNameStatus_REAL_NAME_STATUS_VERIFIED {
		t.Fatalf("status = %v, want %v", reply.GetStatus(), v1.RealNameStatus_REAL_NAME_STATUS_VERIFIED)
	}

	status, err := service.GetRealNameStatus(context.Background(), &v1.GetRealNameStatusRequest{
		PassengerId: "passenger-1",
	})
	if err != nil {
		t.Fatalf("GetRealNameStatus() error = %v", err)
	}
	if status.GetRealName() != "张*" {
		t.Fatalf("real_name = %q, want masked name", status.GetRealName())
	}
	if status.GetIdCardNo() != "1101**********1234" {
		t.Fatalf("id_card_no = %q, want masked id card", status.GetIdCardNo())
	}
	if status.GetVerifiedAt() == nil {
		t.Fatalf("verified_at is nil")
	}
}

func TestSubmitRealName_Rejected(t *testing.T) {
	service := newTestUserService(t, fakeRealNameVerifier{matched: false, message: "not match"})

	reply, err := service.SubmitRealName(context.Background(), &v1.SubmitRealNameRequest{
		PassengerId: "passenger-2",
		RealName:    "李四",
		IdCardNo:    "110101199003071235",
	})
	if err != nil {
		t.Fatalf("SubmitRealName() error = %v", err)
	}
	if reply.GetStatus() != v1.RealNameStatus_REAL_NAME_STATUS_REJECTED {
		t.Fatalf("status = %v, want %v", reply.GetStatus(), v1.RealNameStatus_REAL_NAME_STATUS_REJECTED)
	}

	status, err := service.GetRealNameStatus(context.Background(), &v1.GetRealNameStatusRequest{
		PassengerId: "passenger-2",
	})
	if err != nil {
		t.Fatalf("GetRealNameStatus() error = %v", err)
	}
	if status.GetRejectReason() != "not match" {
		t.Fatalf("reject_reason = %q, want not match", status.GetRejectReason())
	}
}
