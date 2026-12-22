package handler

import (
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
)

type messageHistoryResponse struct {
	Items   []messageResponse `json:"items"`
	HasMore bool              `json:"has_more"`
}

func messageHistoryResponseFromDomain(result serviceim.ListHistoryResult) (messageHistoryResponse, error) {
	items := make([]messageResponse, 0, len(result.Items))
	for _, item := range result.Items {
		message, err := messageResponseFromDomain(item.Message, item.IsSelf)
		if err != nil {
			return messageHistoryResponse{}, err
		}
		items = append(items, message)
	}
	return messageHistoryResponse{Items: items, HasMore: result.HasMore}, nil
}
