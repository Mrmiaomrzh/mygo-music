package app

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

type togetherState struct {
	a *app

	room     *music.TogetherRoom
	playlist []music.Track
	invite   string
	busy     bool
	err      string
	notice   string

	host bool
	myID string

	gen int

	// resumed says the room the settings kept was asked about.
	resumed bool

	// restoring says the queue and the command still have to be taken from
	// the room, on the first sync after rejoining it.
	restoring bool

	lastSync, lastBeat, lastStatus time.Time
	syncing                        bool
	beating                        bool
	statusing                      bool
	reporting                      bool
	publishing                     bool

	lastSeq   int64
	missing   int
	lastTrack string
	lastPlay  bool
	lastPos   time.Duration
	lastQueue string

	version   int64
	clientSeq int64

	suppressUntil time.Time
	pending       *togetherPending
	pendingSince  time.Time
}

type togetherPending struct {
	trackID  string
	progress time.Duration
	playing  bool
}

func newTogether(a *app) *togetherState { return &togetherState{a: a} }

func (t *togetherState) source() music.TogetherSource {
	if t == nil || t.a == nil || t.a.library == nil {
		return nil
	}
	src, _ := t.a.library.src.(music.TogetherSource)
	return src
}

func (t *togetherState) active() bool { return t != nil && t.room != nil }

// playMode is the room's name for how the queue repeats here.
func (t *togetherState) playMode() string {
	if t.a.pl.Shuffle() {
		return "RANDOM"
	}
	if t.a.pl.Repeat() == player.RepeatOne {
		return "SINGLE_LOOP"
	}
	return "ORDER_LOOP"
}

// changed shows what Listen Together is doing now in the settings window.
func (t *togetherState) changed() {
	if t == nil {
		return
	}
	bump(t.a.togetherRev)
	t.a.redraw()
}

func (t *togetherState) setErr(err error) {
	t.notice = ""
	if err == nil {
		t.err = ""
	} else {
		t.err = err.Error()
	}
	t.busy = false
	t.changed()
}

func (t *togetherState) accountID() string {
	if t.a == nil || t.a.library == nil || t.a.library.account == nil {
		return ""
	}
	return t.a.library.account.ID
}

func (t *togetherState) copyInvite() {
	if t == nil {
		return
	}
	if err := copyText(t.inviteLink()); err != nil {
		t.err, t.notice = err.Error(), ""
	} else {
		t.err, t.notice = "", T("Invite link copied")
	}
	t.changed()
}

func (t *togetherState) create() {
	if t == nil || t.busy || t.room != nil {
		return
	}
	src := t.source()
	if src == nil {
		t.err = T("The source playing doesn't do Listen Together")
		t.changed()
		return
	}
	t.busy, t.err = true, ""
	t.changed()
	myID := t.accountID()
	gen := t.gen
	go func() {
		room, err := src.TogetherCreate()
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			if err != nil {
				t.setErr(err)
				return
			}
			if room == nil {
				t.setErr(errors.New(T("NetEase didn't return a Listen Together room")))
				return
			}
			t.begin(room, true, myID)
		})
	}()
}

func (t *togetherState) join(invite string) {
	if t == nil || t.busy || t.room != nil {
		return
	}
	invite = strings.TrimSpace(invite)
	if invite == "" {
		t.err = T("Paste a Listen Together invite first")
		t.changed()
		return
	}
	src := t.source()
	if src == nil {
		t.err = T("The source playing doesn't do Listen Together")
		t.changed()
		return
	}
	t.busy, t.err = true, ""
	t.changed()
	myID := t.accountID()
	gen := t.gen
	go func() {
		room, err := src.TogetherJoin(invite)
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			if err != nil {
				t.setErr(err)
				return
			}
			if room == nil {
				t.setErr(errors.New(T("NetEase didn't return a Listen Together room")))
				return
			}
			t.begin(room, false, myID)
		})
	}()
}

func (t *togetherState) begin(room *music.TogetherRoom, host bool, myID string) {
	t.stop()
	t.gen++
	t.room, t.host, t.myID = room, host, myID
	t.playlist = nil
	t.lastQueue = queueHash(t.queueTracks())
	if host {
		t.playlist = t.queueTracks()
	}
	t.err, t.busy = "", false
	t.missing = 0
	t.lastSeq, t.version, t.clientSeq = 0, 0, 1
	t.lastTrack, t.lastPlay, t.lastPos = "", t.a.pl.Playing(), t.a.pl.Position()
	if !host {
		if tr := t.a.pl.Current(); tr != nil {
			t.lastTrack = tr.ID
		}
	}
	t.suppressUntil, t.pending = time.Time{}, nil
	t.lastSync, t.lastBeat, t.lastStatus = time.Time{}, time.Time{}, time.Time{}
	t.persist()
	t.changed()
	if host {
		// A room with no play command leaves the other side waiting, so say
		// what is playing before anyone joins.
		t.publish()
		if tr := t.a.pl.Current(); tr != nil {
			t.report("GOTO", tr.ID, t.a.pl.Playing(), t.a.pl.Position())
		}
	}
	t.tick(t.gen)
}

func (t *togetherState) stop() {
	t.gen++
	t.room, t.playlist, t.pending = nil, nil, nil
	t.notice = ""
	t.syncing, t.beating, t.statusing, t.reporting, t.publishing = false, false, false, false, false
}

func (t *togetherState) leave() {
	if t == nil || t.room == nil {
		return
	}
	roomID := t.room.ID
	src := t.source()
	t.stop()
	t.clearPersisted()
	t.err, t.busy = "", false
	t.changed()
	if src != nil {
		go src.TogetherLeave(roomID)
	}
}

// close stops the session as the app quits. It leaves the room as it is: the
// settings keep it, and the next start joins it again. Only leaving the room
// in the settings ends it for everyone there.
func (t *togetherState) close() {
	if t == nil || t.room == nil {
		return
	}
	t.persist()
	t.stop()
}

// persist keeps the room in the settings, for the next start to join again.
func (t *togetherState) persist() {
	if t == nil || t.room == nil || t.a == nil {
		return
	}
	s := &t.a.settings
	source := ""
	if t.a.library != nil {
		source = t.a.library.id
	}
	if s.TogetherRoom == t.room.ID && s.TogetherHost == t.host &&
		s.TogetherSource == source && s.TogetherUser == t.myID {
		return
	}
	s.TogetherRoom, s.TogetherHost = t.room.ID, t.host
	s.TogetherSource, s.TogetherUser = source, t.myID
	s.save()
}

// clearPersisted forgets the room the settings kept.
func (t *togetherState) clearPersisted() {
	if t == nil || t.a == nil {
		return
	}
	s := &t.a.settings
	if s.TogetherRoom == "" && s.TogetherSource == "" && s.TogetherUser == "" && !s.TogetherHost {
		return
	}
	s.TogetherRoom, s.TogetherSource, s.TogetherUser, s.TogetherHost = "", "", "", false
	s.save()
}

// resume joins the room the settings kept when the app starts again, if the
// server still has the account in it. It runs once the account is known.
func (t *togetherState) resume() {
	if t == nil || t.room != nil || t.resumed || t.a == nil || t.a.library == nil {
		return
	}
	s := t.a.settings
	if s.TogetherRoom == "" || s.TogetherSource != t.a.library.id || s.TogetherUser == "" {
		return
	}
	myID := t.accountID()
	if myID == "" || myID != s.TogetherUser {
		return
	}
	src := t.source()
	if src == nil || !t.a.library.can("togetherStatus") {
		return
	}
	t.resumed = true
	gen := t.gen
	go func() {
		room, err := src.TogetherStatus()
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			if err != nil {
				// The room may still be there: ask again if the account loads again.
				t.resumed = false
				return
			}
			if room == nil || room.ID != s.TogetherRoom {
				t.clearPersisted()
				return
			}
			t.rejoin(room, s.TogetherHost, myID)
		})
	}()
}

// rejoin takes back a room the settings kept, following the playlist and the
// command the server has for it, without publishing the local queue over the
// room's.
func (t *togetherState) rejoin(room *music.TogetherRoom, keptHost bool, myID string) {
	t.stop()
	t.gen++
	host := room.CreatorID == myID
	if room.CreatorID == "" {
		host = keptHost
	}
	t.room, t.host, t.myID = room, host, myID
	t.playlist = nil
	t.err, t.busy, t.notice = "", false, ""
	t.missing = 0
	t.lastSeq, t.version, t.clientSeq = 0, 0, 1
	t.lastTrack, t.lastPlay, t.lastPos = "", t.a.pl.Playing(), t.a.pl.Position()
	if tr := t.a.pl.Current(); tr != nil {
		t.lastTrack = tr.ID
	}
	// As host, a queue it didn't change publishes nothing: the room's list is
	// already the truth.
	t.lastQueue = queueHash(t.queueTracks())
	t.suppressUntil, t.pending = time.Time{}, nil
	t.lastSync, t.lastBeat, t.lastStatus = time.Time{}, time.Time{}, time.Time{}
	t.restoring = true
	t.changed()
	t.tick(t.gen)
}

func (t *togetherState) tick(gen int) {
	if t == nil || t.a == nil || gen != t.gen || t.room == nil {
		return
	}
	now := time.Now()
	if !t.syncing && now.Sub(t.lastSync) >= 2*time.Second {
		t.lastSync, t.syncing = now, true
		t.poll(gen)
	}
	if !t.beating && now.Sub(t.lastBeat) >= 5*time.Second {
		t.lastBeat, t.beating = now, true
		t.heartbeat(gen)
	}
	if !t.statusing && now.Sub(t.lastStatus) >= 15*time.Second {
		t.lastStatus, t.statusing = now, true
		t.refreshRoom(gen)
	}
	t.monitor(now)
	t.applyPending(now)
	time.AfterFunc(500*time.Millisecond, func() {
		t.a.post(func() { t.tick(gen) })
	})
}

func (t *togetherState) poll(gen int) {
	src, roomID := t.source(), t.room.ID
	if src == nil {
		t.syncing = false
		return
	}
	go func() {
		sync, err := src.TogetherSync(roomID)
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			t.syncing = false
			if err != nil {
				t.err = err.Error()
				t.changed()
				return
			}
			t.applySync(sync)
		})
	}()
}

func (t *togetherState) heartbeat(gen int) {
	src, roomID := t.source(), t.room.ID
	if src == nil {
		t.beating = false
		return
	}
	song, playing, pos := "", t.a.pl.Playing(), t.a.pl.Position()
	if tr := t.a.pl.Current(); tr != nil {
		song = tr.ID
	}
	status := "PAUSE"
	if playing {
		status = "PLAY"
	}
	go func() {
		err := src.TogetherHeartbeat(roomID, song, status, pos.Milliseconds())
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			t.beating = false
			if err != nil {
				t.err = err.Error()
				t.changed()
			}
		})
	}()
}

func (t *togetherState) monitor(now time.Time) {
	if now.Before(t.suppressUntil) || t.pending != nil {
		return
	}
	var song string
	if tr := t.a.pl.Current(); tr != nil {
		song = tr.ID
	}
	playing, pos := t.a.pl.Playing(), t.a.pl.Position()
	command := ""
	switch {
	case song != t.lastTrack:
		command = "GOTO"
	case playing != t.lastPlay:
		if playing {
			command = "PLAY"
		} else {
			command = "PAUSE"
		}
	case absDuration(pos-t.lastPos) > 3*time.Second:
		command = "PROGRESS"
	}
	if command != "" && !t.reporting {
		t.report(command, song, playing, pos)
		return
	}
	t.lastPos = pos
	if !t.publishing {
		if hash := queueHash(t.queueTracks()); hash != t.lastQueue {
			t.lastQueue = hash
			t.publish()
		}
	}
}

func (t *togetherState) report(command, song string, playing bool, pos time.Duration) {
	src, roomID := t.source(), t.room.ID
	if src == nil {
		return
	}
	status := "PAUSE"
	if playing {
		status = "PLAY"
	}
	former := t.lastTrack
	if former == "" {
		former = "-1"
	}
	t.clientSeq++
	seq := t.clientSeq
	t.reporting = true
	t.lastTrack, t.lastPlay, t.lastPos = song, playing, pos
	gen := t.gen
	go func() {
		err := src.TogetherReport(roomID, music.TogetherCommand{
			Type: command, PlayStatus: status, Progress: pos.Milliseconds(),
			FormerSongID: former, TargetSongID: song, ClientSeq: seq,
		})
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			t.reporting = false
			if err != nil {
				t.err = err.Error()
				t.changed()
			}
		})
	}()
}

func (t *togetherState) publish() {
	src, roomID := t.source(), t.room.ID
	if src == nil {
		return
	}
	tracks := t.queueTracks()
	t.playlist = append([]music.Track(nil), tracks...)
	ids := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		if tr.ID != "" {
			ids = append(ids, tr.ID)
		}
	}
	t.version++
	version := t.version
	mode := t.playMode()
	t.publishing = true
	gen := t.gen
	go func() {
		err := src.TogetherPlaylist(roomID, version, mode, ids)
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			t.publishing = false
			if err != nil {
				t.err = err.Error()
				t.changed()
			}
		})
	}()
}

func (t *togetherState) applySync(sync *music.TogetherSync) {
	if sync == nil {
		return
	}
	if len(sync.Tracks) > 0 {
		if !t.restoring {
			t.followPlaylist(sync.Tracks)
		} else {
			t.playlist = append([]music.Track(nil), sync.Tracks...)
		}
	}
	if t.restoring && len(sync.Tracks) > 0 {
		t.restore(sync, time.Now())
		return
	}
	cmd := sync.Command
	if cmd.ServerSeq != 0 && cmd.ServerSeq <= t.lastSeq {
		return
	}
	if cmd.ServerSeq != 0 {
		t.lastSeq = cmd.ServerSeq
	}
	if cmd.Type == "" || (t.myID != "" && cmd.UserID == t.myID) {
		return
	}
	t.applyCommand(cmd)
}

// followPlaylist takes the room's list as the queue's play order, keeping
// the track playing at its place in it: an edit to the room any member made.
func (t *togetherState) followPlaylist(tracks []music.Track) {
	t.playlist = append([]music.Track(nil), tracks...)
	if queueHash(tracks) != queueHash(t.queueTracks()) {
		if t.a.pl.AdoptQueue(tracks) {
			t.changed()
		}
	}
	t.lastQueue = queueHash(tracks)
}

// restore takes the room's list and the command it last played on the first
// sync after rejoining: a room that is playing is followed from where it is,
// and one that is paused loads the room's queue and stays at the progress it
// was left on, paused.
func (t *togetherState) restore(sync *music.TogetherSync, now time.Time) {
	cmd := sync.Command
	plan := planTogetherRestore(t.playlist, cmd, now, t.a.pl.Current(), t.a.pl.Position())
	t.a.pl.PlayTrack(t.playlist, plan.index)
	if plan.pos > 0 {
		t.a.pl.Seek(plan.pos)
	}
	t.a.pl.SetPlaying(plan.playing)
	t.lastTrack, t.lastPlay, t.lastPos = plan.target, plan.playing, plan.pos
	t.lastQueue = queueHash(t.queueTracks())
	if cmd.ServerSeq != 0 {
		t.lastSeq = cmd.ServerSeq
	}
	t.suppressUntil = now.Add(3 * time.Second)
	t.restoring = false
	t.changed()
}

type togetherRestorePlan struct {
	index   int
	target  string
	pos     time.Duration
	playing bool
}

// planTogetherRestore picks what rejoining a room plays: the track its last
// command names, or the one this app had when the room has no command, and
// the progress that command left it on, or this app's own for that track when
// the room is paused and never moved it.
func planTogetherRestore(tracks []music.Track, cmd music.TogetherCommand, now time.Time, current *music.Track, localPos time.Duration) togetherRestorePlan {
	target := cmd.TargetSongID
	if target == "" || target == "-1" {
		target = ""
		if current != nil && trackIndex(tracks, current.ID) >= 0 {
			target = current.ID
		}
	}
	index := trackIndex(tracks, target)
	if index < 0 {
		index = 0
		target = tracks[0].ID
	}
	playing := cmd.Type != "" && togetherPlaying(cmd)
	pos := togetherProgress(cmd, now)
	if pos == 0 && current != nil && current.ID == target {
		pos = localPos
	}
	return togetherRestorePlan{index: index, target: target, pos: pos, playing: playing}
}

func (t *togetherState) applyCommand(cmd music.TogetherCommand) {
	now := time.Now()
	target := cmd.TargetSongID
	if target == "" || target == "-1" {
		if tr := t.a.pl.Current(); tr != nil {
			target = tr.ID
		}
	}
	current := ""
	if tr := t.a.pl.Current(); tr != nil {
		current = tr.ID
	}
	if target != "" && target != current {
		list, index := t.playlist, trackIndex(t.playlist, target)
		if index < 0 {
			list = t.a.pl.Queue()
			index = trackIndex(list, target)
		}
		if index >= 0 {
			t.a.pl.PlayQueue(list, index)
			t.lastQueue = queueHash(t.queueTracks())
			t.pending = &togetherPending{
				trackID: target, progress: togetherProgress(cmd, now), playing: togetherPlaying(cmd),
			}
			t.pendingSince = now
			t.suppressUntil = now.Add(3 * time.Second)
			return
		}
	}
	t.playback(cmd, target, now)
}

func (t *togetherState) playback(cmd music.TogetherCommand, target string, now time.Time) {
	pos := togetherProgress(cmd, now)
	if absDuration(t.a.pl.Position()-pos) > 2*time.Second {
		t.a.pl.Seek(pos)
	}
	playing := togetherPlaying(cmd)
	t.a.pl.SetPlaying(playing)
	t.lastTrack, t.lastPlay, t.lastPos = target, playing, pos
	t.suppressUntil = now.Add(3 * time.Second)
}

func (t *togetherState) applyPending(now time.Time) {
	if t.pending == nil {
		return
	}
	tr := t.a.pl.Current()
	if tr == nil || tr.ID != t.pending.trackID {
		if now.Sub(t.pendingSince) > 10*time.Second {
			t.pending = nil
		}
		return
	}
	if !t.a.pl.Ready() && now.Sub(t.pendingSince) < 8*time.Second {
		return
	}
	p := t.pending
	t.pending = nil
	pos := p.progress
	if p.playing {
		pos += now.Sub(t.pendingSince)
	}
	t.a.pl.Seek(pos)
	t.a.pl.SetPlaying(p.playing)
	t.lastTrack, t.lastPlay, t.lastPos = p.trackID, p.playing, pos
	t.suppressUntil = now.Add(3 * time.Second)
}

func (t *togetherState) refreshRoom(gen int) {
	src, roomID := t.source(), ""
	if t.room != nil {
		roomID = t.room.ID
	}
	if src == nil || roomID == "" || t.a.library == nil || !t.a.library.can("togetherStatus") {
		t.statusing = false
		return
	}
	go func() {
		room, err := src.TogetherStatus()
		t.a.post(func() {
			if gen != t.gen {
				return
			}
			t.statusing = false
			if err != nil {
				return
			}
			if room == nil || room.ID != roomID {
				t.missing++
				if t.missing >= 3 {
					t.stop()
					t.clearPersisted()
					t.err = T("The room has ended")
					t.changed()
				}
				return
			}
			t.missing = 0
			t.room = room
			t.changed()
		})
	}()
}

func (a *app) openTogether() {
	a.openSettings()
	a.settingsPage.Set("together")
	a.redraw()
}

func (t *togetherState) memberNames() string {
	if t == nil || t.room == nil {
		return ""
	}
	names := make([]string, 0, len(t.room.Members))
	for _, m := range t.room.Members {
		if m.Name != "" {
			names = append(names, m.Name)
		}
	}
	return strings.Join(names, ", ")
}

func (t *togetherState) inviteLink() string {
	if t == nil || t.room == nil {
		return ""
	}
	inviter := t.room.CreatorID
	if inviter == "" {
		inviter = t.myID
	}
	return fmt.Sprintf("https://st.music.163.com/listen-together/share/index.html?roomId=%s&inviterId=%s",
		url.QueryEscape(t.room.ID), url.QueryEscape(inviter))
}

func trackIndex(tracks []music.Track, id string) int {
	for i, tr := range tracks {
		if tr.ID == id {
			return i
		}
	}
	return -1
}

func queueHash(tracks []music.Track) string {
	var b strings.Builder
	for _, tr := range tracks {
		b.WriteString(tr.ID)
		b.WriteByte('\n')
	}
	return b.String()
}

// queueTracks returns the queue in the order it plays.
func (t *togetherState) queueTracks() []music.Track {
	order, _ := t.a.pl.PlayOrder()
	q := t.a.pl.Queue()
	out := make([]music.Track, 0, len(order))
	for _, i := range order {
		if i >= 0 && i < len(q) {
			out = append(out, q[i])
		}
	}
	return out
}

// togetherPlaying is whether a room command wants the track playing.
func togetherPlaying(cmd music.TogetherCommand) bool {
	return !strings.EqualFold(cmd.PlayStatus, "PAUSE") && !strings.EqualFold(cmd.Type, "PAUSE")
}

// togetherProgress is where a room command says the track is now: its
// progress plus the time since the server stamped it, so a poll that lands
// late still seeks to the right place.
func togetherProgress(cmd music.TogetherCommand, now time.Time) time.Duration {
	pos := time.Duration(cmd.Progress) * time.Millisecond
	if pos < 0 {
		pos = 0
	}
	if !togetherPlaying(cmd) || cmd.ServerSeq <= 1_000_000_000_000 {
		return pos
	}
	if delta := now.UnixMilli() - cmd.ServerSeq; delta > 0 && delta < 600_000 {
		pos += time.Duration(delta) * time.Millisecond
	}
	return pos
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
