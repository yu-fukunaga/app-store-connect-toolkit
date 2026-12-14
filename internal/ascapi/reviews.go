package ascapi

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Review is a customer review on the App Store.
type Review struct {
	ID          string `json:"id"`
	Rating      int    `json:"rating"`
	Title       string `json:"title,omitempty"`
	Body        string `json:"body,omitempty"`
	Reviewer    string `json:"reviewer,omitempty"`
	Territory   string `json:"territory,omitempty"`
	CreatedDate string `json:"created_date"`
	// Response is the developer's reply, if there is one.
	Response *ReviewResponse `json:"response,omitempty"`
}

// ReviewResponse is the developer's reply to a review.
type ReviewResponse struct {
	Body string `json:"body"`
	// State is PUBLISHED or PENDING_PUBLISH.
	State            string `json:"state,omitempty"`
	LastModifiedDate string `json:"last_modified_date,omitempty"`
}

// ListReviews returns the customer reviews of an app, newest first. A
// rating of 1 to 5 lists only reviews with that many stars; 0 lists all.
func (c *Client) ListReviews(ctx context.Context, appID string, rating, limit int) (Page[Review], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[Review]{}, err
	}
	if rating < 0 || rating > 5 {
		return Page[Review]{}, fmt.Errorf("rating must be between 1 and 5, got %d", rating)
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[Review]{}, err
	}
	query := url.Values{
		"limit":                           {n},
		"sort":                            {"-createdDate"},
		"fields[customerReviews]":         {"rating,title,body,reviewerNickname,createdDate,territory,response"},
		"include":                         {"response"},
		"fields[customerReviewResponses]": {"responseBody,state,lastModifiedDate"},
	}
	if rating != 0 {
		query.Set("filter[rating]", strconv.Itoa(rating))
	}
	doc, err := getList[struct {
		Rating           int    `json:"rating"`
		Title            string `json:"title"`
		Body             string `json:"body"`
		ReviewerNickname string `json:"reviewerNickname"`
		CreatedDate      string `json:"createdDate"`
		Territory        string `json:"territory"`
	}](ctx, c, "/v1/apps/"+appID+"/customerReviews", query)
	if err != nil {
		return Page[Review]{}, err
	}
	inc := indexIncluded(doc.Included)
	page := Page[Review]{Items: make([]Review, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		var resp *ReviewResponse
		if ref := r.related("response"); ref.ID != "" {
			x := attrsOf[struct {
				ResponseBody     string `json:"responseBody"`
				State            string `json:"state"`
				LastModifiedDate string `json:"lastModifiedDate"`
			}](inc, ref)
			resp = &ReviewResponse{Body: x.ResponseBody, State: x.State, LastModifiedDate: x.LastModifiedDate}
		}
		page.Items = append(page.Items, Review{
			ID:          r.ID,
			Rating:      a.Rating,
			Title:       a.Title,
			Body:        a.Body,
			Reviewer:    a.ReviewerNickname,
			Territory:   a.Territory,
			CreatedDate: a.CreatedDate,
			Response:    resp,
		})
	}
	return page, nil
}
