package service

func (s *JobService) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

func (s *JobService) notifyLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}
