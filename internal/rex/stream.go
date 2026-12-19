package rex

import "context"

type Stream struct {
	process Process
}

func (s *Stream) PID() int {
	return s.process.PID()
}

func (s *Stream) Next(ctx context.Context) (Event, error) {
	line, err := s.process.Next(ctx)
	if err != nil {
		return Event{}, err
	}
	return ParseEvent(line)
}

func (s *Stream) Discard() {
	s.process.Discard()
}

func (s *Stream) Close() {
	s.process.Close()
}
