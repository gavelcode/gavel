package services

import (
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

type Verdict int

const (
	Refused Verdict = iota
	Admitted
	ChangePasswordOnly
)

func (v Verdict) String() string {
	switch v {
	case Admitted:
		return "admitted"
	case ChangePasswordOnly:
		return "change-password-only"
	default:
		return "refused"
	}
}

func AdmitLogin(memberAdmitted bool, credential passwordcredential.PasswordCredential, at time.Time) Verdict {
	if credential.RefusesAttemptsAt(at) {
		return Refused
	}
	return settle(memberAdmitted, credential)
}

func AdmitSession(
	memberAdmitted bool, activeSince time.Time, credential passwordcredential.PasswordCredential, opened session.Session, at time.Time,
) Verdict {
	if opened.IsExpired(at) || opened.CreatedAt().Before(activeSince) || !opened.PasswordSetAt().Equal(credential.ChangedAt()) {
		return Refused
	}
	return settle(memberAdmitted, credential)
}

func AdmitToken(memberAdmitted bool, origin password.Origin, validity apitokenvo.Validity, at time.Time) Verdict {
	if validity.HasEnded(at) {
		return Refused
	}
	return settleOrigin(memberAdmitted, origin)
}

func AdmitIssuingToken(memberAdmitted bool, credential passwordcredential.PasswordCredential) Verdict {
	return settle(memberAdmitted, credential)
}

func settle(memberAdmitted bool, credential passwordcredential.PasswordCredential) Verdict {
	return settleOrigin(memberAdmitted, credential.Origin())
}

func settleOrigin(memberAdmitted bool, origin password.Origin) Verdict {
	if !memberAdmitted {
		return Refused
	}
	if origin.MustBeChanged() {
		return ChangePasswordOnly
	}
	return Admitted
}

type Operation string

const (
	ReadOwnProfile    Operation = "read-own-profile"
	ChangeOwnPassword Operation = "change-own-password"
	EndOwnSession     Operation = "end-own-session"
)

func PermittedWhileChangingPassword(operation Operation) bool {
	switch operation {
	case ReadOwnProfile, ChangeOwnPassword, EndOwnSession:
		return true
	default:
		return false
	}
}
