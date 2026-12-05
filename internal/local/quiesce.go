package local

// StopScanning waits for this source's current background indexer before its
// managed data is snapshotted or atomically replaced. Call Rescan to resume.
func (s *Source) StopScanning() {
	s.mu.Lock()
	if s.cancelScan != nil {
		s.cancelScan()
	}
	s.scanGen++
	done := s.scanDone
	s.mu.Unlock()
	if done != nil {
		<-done
	}
	s.saveMu.Lock()
	s.saveMu.Unlock()
}
