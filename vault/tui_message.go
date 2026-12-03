package main

import "github.com/Donnywork/localvault/internal/envelope"

func (s *vaultSession) signPersonalMessage(req *envelope.PersonalMessage) error {
	var err error
	s.response, err = approvePersonalMessage(s.t, s.Vault, req)
	if err != nil {
		return err
	}
	if err = s.t.Printf("Message signed. Use show, copy or save while this session is unlocked.\n"); err != nil {
		return err
	}
	return s.writeResponse("copy", s.response)
}
