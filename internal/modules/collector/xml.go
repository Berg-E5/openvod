package collector

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// MacCMS XML RSS schema compatibility (?ac=list / ?ac=videolist)
type macCMSXMLRSS struct {
	XMLName xml.Name `xml:"rss"`
	Class   struct {
		Types []struct {
			ID   string `xml:"id,attr"`
			Name string `xml:",chardata"`
		} `xml:"ty"`
	} `xml:"class"`
	List struct {
		Page      int `xml:"page,attr"`
		PageCount int `xml:"pagecount,attr"`
		Total     int `xml:"recordcount,attr"`
		Videos    []struct {
			ID       int64  `xml:"id"`
			TypeID   int64  `xml:"tid"`
			TypeName string `xml:"type"`
			Name     string `xml:"name"`
			Sub      string `xml:"subname"`
			Pic      string `xml:"pic"`
			Lang     string `xml:"lang"`
			Area     string `xml:"area"`
			Year     string `xml:"year"`
			Note     string `xml:"note"`
			Actor    string `xml:"actor"`
			Director string `xml:"director"`
			Des      string `xml:"des"`
			DL       struct {
				DDs []struct {
					Flag string `xml:"flag,attr"`
					Text string `xml:",chardata"`
				} `xml:"dd"`
			} `xml:"dl"`
		} `xml:"video"`
	} `xml:"list"`
}

func ParseMacCMSXMLCategories(raw []byte) ([]RemoteCategory, error) {
	var rss macCMSXMLRSS
	if err := xml.Unmarshal(raw, &rss); err != nil {
		return nil, fmt.Errorf("decode maccms xml categories: %w", err)
	}
	out := make([]RemoteCategory, 0, len(rss.Class.Types))
	for _, t := range rss.Class.Types {
		if id := strings.TrimSpace(t.ID); id != "" {
			out = append(out, RemoteCategory{
				TypeID:   id,
				TypeName: strings.TrimSpace(t.Name),
			})
		}
	}
	return out, nil
}

func ParseMacCMSXMLDetail(raw []byte) (*MacCMSResponse, error) {
	var rss macCMSXMLRSS
	if err := xml.Unmarshal(raw, &rss); err != nil {
		return nil, fmt.Errorf("decode maccms xml detail: %w", err)
	}
	items := make([]MacCMSItem, 0, len(rss.List.Videos))
	for _, v := range rss.List.Videos {
		var flags, urls []string
		for _, dd := range v.DL.DDs {
			f := strings.TrimSpace(dd.Flag)
			u := strings.TrimSpace(dd.Text)
			if f != "" && u != "" {
				flags = append(flags, f)
				urls = append(urls, u)
			}
		}
		items = append(items, MacCMSItem{
			VodID:       v.ID,
			TypeID:      v.TypeID,
			TypeName:    strings.TrimSpace(v.TypeName),
			VodName:     strings.TrimSpace(v.Name),
			VodSub:      strings.TrimSpace(v.Sub),
			VodPic:      strings.TrimSpace(v.Pic),
			VodContent:  strings.TrimSpace(v.Des),
			VodYear:     strings.TrimSpace(v.Year),
			VodArea:     strings.TrimSpace(v.Area),
			VodLang:     strings.TrimSpace(v.Lang),
			VodDirector: strings.TrimSpace(v.Director),
			VodActor:    strings.TrimSpace(v.Actor),
			VodRemarks:  strings.TrimSpace(v.Note),
			VodPlayFrom: strings.Join(flags, "$$$"),
			VodPlayURL:  strings.Join(urls, "$$$"),
		})
	}
	return &MacCMSResponse{
		Code:      1,
		Page:      rss.List.Page,
		PageCount: rss.List.PageCount,
		Total:     rss.List.Total,
		List:      items,
	}, nil
}
