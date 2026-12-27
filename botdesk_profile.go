package discord

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"unicode/utf8"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	maxAboutRunes    = 400
	maxNicknameRunes = 32
	maxPictureBytes  = 10 << 20
	pictureJPEG      = "jpeg"
	picturePNG       = "png"
	pictureGIF       = "gif"
)

func validateProfile(change contracts.BotProfileChange) error {
	if change.About != nil && utf8.RuneCountInString(*change.About) > maxAboutRunes {
		return refusedProfile("about is longer than %d characters", maxAboutRunes)
	}
	if change.Nickname != nil && utf8.RuneCountInString(*change.Nickname) > maxNicknameRunes {
		return refusedProfile("nickname is longer than %d characters", maxNicknameRunes)
	}
	for _, picture := range []*contracts.Picture{change.Image, change.Banner} {
		if picture == nil {
			continue
		}
		if err := validPicture(*picture); err != nil {
			return err
		}
	}
	return nil
}

func validPicture(picture contracts.Picture) error {
	if len(picture.Data) == 0 {
		return nil
	}
	switch picture.Format {
	case picturePNG, pictureJPEG, pictureGIF:
	default:
		return refusedProfile("picture format %q is not accepted", picture.Format)
	}
	if len(picture.Data) > maxPictureBytes {
		return refusedProfile("picture is larger than %d bytes", maxPictureBytes)
	}
	_, decoded, err := decodePicture(picture.Data)
	if err != nil {
		return refusedProfile("picture is not a readable %s", picture.Format)
	}
	if decoded != picture.Format {
		return refusedProfile("picture is %s, declared as %s", decoded, picture.Format)
	}
	return nil
}

func decodePicture(data []byte) (image.Config, string, error) {
	reader := bytes.NewReader(data)
	var (
		config image.Config
		format string
		err    error
	)
	switch http.DetectContentType(data) {
	case "image/" + picturePNG:
		format = picturePNG
		config, err = png.DecodeConfig(reader)
	case "image/" + pictureJPEG:
		format = pictureJPEG
		config, err = jpeg.DecodeConfig(reader)
	case "image/" + pictureGIF:
		format = pictureGIF
		config, err = gif.DecodeConfig(reader)
	default:
		err = image.ErrFormat
	}
	return config, format, err
}

func refusedProfile(format string, args ...any) error {
	return fmt.Errorf("%w: %s", contracts.ErrBotProfileRefused, fmt.Sprintf(format, args...))
}

func profileGuild(ctx context.Context, client *dctl.Client, change contracts.BotProfileChange) (string, error) {
	if change.Nickname == nil {
		return "", nil
	}
	guilds, err := client.Guilds().List(ctx)
	if err != nil {
		return "", fmt.Errorf("list the bot servers: %w", err)
	}
	if len(guilds) != 1 {
		return "", refusedProfile("the nickname needs the bot in exactly one server, it is in %d", len(guilds))
	}
	return guilds[0].ID, nil
}

func writeProfile(ctx context.Context, client *dctl.Client, guildID string, change contracts.BotProfileChange) error {
	self := client.Self()
	if change.About != nil {
		if err := self.SetDescription(ctx, *change.About); err != nil {
			return profileWriteError("about", err)
		}
	}
	if change.Nickname != nil {
		if err := self.SetNickname(ctx, guildID, *change.Nickname); err != nil {
			return profileWriteError("nickname", err)
		}
	}
	if change.Image != nil {
		if err := self.SetImages(ctx, dctl.ImageChange{Avatar: imageOf(*change.Image)}); err != nil {
			return profileWriteError("image", err)
		}
	}
	if change.Banner != nil {
		if err := self.SetImages(ctx, dctl.ImageChange{Banner: imageOf(*change.Banner)}); err != nil {
			return profileWriteError("banner", err)
		}
	}
	return nil
}

func imageOf(picture contracts.Picture) *dctl.Image {
	return &dctl.Image{Data: picture.Data, ContentType: "image/" + picture.Format}
}

func profileWriteError(field string, err error) error {
	if _, ok := errors.AsType[*dctl.UnsupportedImageError](err); ok {
		return refusedProfile("the platform does not accept the %s picture", field)
	}
	if apiErr, ok := errors.AsType[*dctl.APIError](err); ok && apiErr.Status == http.StatusBadRequest {
		return fmt.Errorf("%w: the platform refused the %s: %w", contracts.ErrBotProfileRefused, field, err)
	}
	return fmt.Errorf("write bot %s: %w", field, err)
}
