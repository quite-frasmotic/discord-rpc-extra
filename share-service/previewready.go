package main

// Preview ready notices: with NOTIFY_PREVIEW_READY on, the notify webhook is told when the
// video preview of a song link the API made (api.go) is done, so the link can be posted with it.

// announcePreview waits for the video preview of song, linked by user as link, and tells the
// webhook it is ready, or that the link will show the picture instead.
func (s *Server) announcePreview(user, link string, song songInfo) {
	job := s.videos.job(song.ID, "API link")
	<-job.done
	name := discordEscape(joinNonEmpty(" - ", song.Artist, song.Title))
	if job.err != nil {
		s.notifyWebhook(user, "⚠️ The video preview of "+name+" could not be made, so its link shows a picture: <"+link+">")
		return
	}
	s.notifyWebhook(user, "🎬 The preview of "+name+" is ready: "+link)
}
