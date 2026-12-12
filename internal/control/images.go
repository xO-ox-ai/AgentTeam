package control

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const imageLimit = 1024 * 1024

type imageInput struct {
	DataURL string `json:"data_url"`
	Name    string `json:"name"`
}

func validImageID(id string) bool {
	b, e := hex.DecodeString(id)
	return e == nil && len(b) == 32 && strings.ToLower(id) == id
}
func (s *Server) mediaDir(group, device, thread string) string {
	path := filepath.Join(s.cfg.DataDir, "images", hashToken(group), hashToken(device))
	if thread != "" {
		path = filepath.Join(path, hashToken(thread))
	}
	return path
}
func decodeImageURL(value string) ([]byte, error) {
	var mime string
	for _, kind := range []string{"image/png", "image/jpeg"} {
		if strings.HasPrefix(value, "data:"+kind+";base64,") {
			mime = kind
			break
		}
	}
	if mime == "" || len(value) > imageLimit*4/3+128 {
		return nil, errors.New("图片只支持 PNG/JPEG，单张压缩后不得超过 1 MiB")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimPrefix(value, "data:"+mime+";base64,"))
	if err != nil || len(raw) > imageLimit {
		return nil, errors.New("图片编码或大小无效")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || "image/"+format != mime || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 || cfg.Width*cfg.Height > 4*1024*1024 {
		return nil, errors.New("图片内容无效或尺寸超过 2048 像素限制")
	}
	if _, _, err = image.Decode(bytes.NewReader(raw)); err != nil {
		return nil, errors.New("图片内容损坏")
	}
	return raw, nil
}
func (s *Server) prepareImages(d Device, thread string, images []imageInput) ([]ChatImage, []any, error) {
	if len(images) > 4 {
		return nil, nil, errors.New("每次最多发送 4 张图片")
	}
	refs := []ChatImage{}
	inputs := []any{}
	if len(images) == 0 {
		return refs, inputs, nil
	}
	blobs := map[string][]byte{}
	for _, v := range images {
		raw, err := decodeImageURL(v.DataURL)
		if err != nil {
			return nil, nil, err
		}
		id := hashToken(v.DataURL)
		name := strings.TrimSpace(v.Name)
		if len([]rune(name)) > 100 {
			name = string([]rune(name)[:100])
		}
		if name == "" {
			name = "图片"
		}
		refs = append(refs, ChatImage{ID: id, Name: name})
		inputs = append(inputs, map[string]any{"type": "image", "url": v.DataURL})
		blobs[id] = raw
	}
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	s.store.mu.Lock()
	live := s.store.data.Devices[d.ID]
	t := s.store.data.Threads[threadKey(d.ID, thread)]
	allowed := live != nil && live.Group == d.Group && live.TokenHash == d.TokenHash && t != nil && t.Group == d.Group
	s.store.mu.Unlock()
	if !allowed {
		return nil, nil, errors.New("终端或会话已移除")
	}
	dir := s.mediaDir(d.Group, d.ID, thread)
	root := filepath.Join(s.cfg.DataDir, "images")
	accountRoot := filepath.Join(root, hashToken(d.Group))
	var total, account int64
	count, ownCount := 0, 0
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if e.Type().IsRegular() {
			info, err := e.Info()
			if err != nil {
				return err
			}
			total += info.Size()
			count++
			if strings.HasPrefix(path, accountRoot+string(os.PathSeparator)) {
				account += info.Size()
				ownCount++
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, errors.New("无法读取图片存储容量")
	}
	var extra int64
	extraCount := 0
	for id, raw := range blobs {
		if _, err := os.Stat(filepath.Join(dir, id+".img")); errors.Is(err, os.ErrNotExist) {
			extra += int64(len(raw))
			extraCount++
		} else if err != nil {
			return nil, nil, errors.New("图片存储不可用")
		}
	}
	if total+extra > 1024*1024*1024 || account+extra > 256*1024*1024 || count+extraCount > 10000 || ownCount+extraCount > 2000 {
		return nil, nil, errors.New("图片存储额度已满，请删除不需要的会话或等待图片过期")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, nil, errors.New("无法创建图片存储目录")
	}
	for id, raw := range blobs {
		path := filepath.Join(dir, id+".img")
		if err := os.WriteFile(path+".tmp", raw, 0600); err != nil {
			return nil, nil, errors.New("无法保存图片")
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			return nil, nil, errors.New("无法保存图片")
		}
	}
	return refs, inputs, nil
}
func (s *Server) getImage(w http.ResponseWriter, r *http.Request, session browserSession) {
	device, thread, id := r.PathValue("device"), r.PathValue("thread"), r.PathValue("image")
	if !validImageID(id) {
		fail(w, 404, "图片不存在")
		return
	}
	if _, ok := s.device(session.Group, device); !ok {
		fail(w, 404, "图片不存在")
		return
	}
	s.store.mu.Lock()
	t := s.store.data.Threads[threadKey(device, thread)]
	allowed := t != nil && t.Group == session.Group
	s.store.mu.Unlock()
	if !allowed {
		fail(w, 404, "图片不存在")
		return
	}
	file, err := os.Open(filepath.Join(s.mediaDir(session.Group, device, thread), id+".img"))
	if err != nil {
		fail(w, 404, "图片不存在或已过期")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > imageLimit || time.Since(info.ModTime()) > 30*24*time.Hour {
		fail(w, 404, "图片已过期")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	header := make([]byte, 512)
	n, _ := file.Read(header)
	w.Header().Set("Content-Type", http.DetectContentType(header[:n]))
	_, _ = file.Seek(0, 0)
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, "image", info.ModTime(), file)
}
func (s *Server) removeImages(group, device, thread string) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	_ = os.RemoveAll(s.mediaDir(group, device, thread))
}
func (s *Server) pruneImages(force bool) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	if !force && time.Since(s.mediaPruned) < time.Hour {
		return
	}
	s.mediaPruned = time.Now()
	root := filepath.Join(s.cfg.DataDir, "images")
	_ = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.Type().IsRegular() {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 30*24*time.Hour {
				_ = os.Remove(path)
			}
		}
		return nil
	})
}

func contentImages(content []nativeContent) []ChatImage {
	images := []ChatImage{}
	for _, c := range content {
		if c.Type != "image" && c.Type != "localImage" {
			continue
		}
		id := c.ImageID
		if id == "" && strings.HasPrefix(c.URL, "data:image/") {
			id = hashToken(c.URL)
		}
		if id != "" && !validImageID(id) {
			id = ""
		}
		name := c.Name
		if name == "" {
			name = "PC 图片"
		}
		images = append(images, ChatImage{ID: id, Name: name})
		if len(images) >= 4 {
			break
		}
	}
	return images
}
