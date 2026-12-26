package discord

import (
	"context"
	"errors"
	"fmt"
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
	return nil
}

func refusedProfile(format string, args ...any) error {
	return fmt.Errorf("%w: %s", contracts.ErrBotProfileRefused, fmt.Sprintf(format, args...))
}

func writeProfile(ctx context.Context, client *dctl.Client, change contracts.BotProfileChange) error {
	self := client.Self()
	if change.About != nil {
		if err := self.SetDescription(ctx, *change.About); err != nil {
			return profileWriteError("about", err)
		}
	}
	if change.Nickname != nil {
		if err := self.SetNickname(ctx, "", *change.Nickname); err != nil {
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
	if apiErr, ok := errors.AsType[*dctl.APIError](err); ok && apiErr.Status == http.StatusBadRequest {
		return fmt.Errorf("%w: the platform refused the %s: %w", contracts.ErrBotProfileRefused, field, err)
	}
	return fmt.Errorf("write bot %s: %w", field, err)
}
