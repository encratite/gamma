package gamma

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"time"

	"github.com/gorilla/websocket"
	
)

const (
	MarketChannelLimit = 500
	BookEvent = "book"
	PriceChangeEvent = "price_change"
	LastTradePriceEvent = "last_trade_price"
)

func GetAssetIDs(markets []Market) []string {
	assetIDs := []string{}
	for _, market := range markets {
		yesTokenID, err := GetCLOBTokenID(market, true)
		if err != nil {
			continue
		}
		assetIDs = append(assetIDs, yesTokenID)
	}
	return assetIDs
}

var clobTokenIdPattern = regexp.MustCompile(`\d+`)

func GetCLOBTokenID(market Market, yes bool) (string, error) {
	tokenIDs := []string{}
	matches := clobTokenIdPattern.FindAllStringSubmatch(market.CLOBTokenIDs, -1)
	for _, match := range matches {
		tokenId := match[0]
		tokenIDs = append(tokenIDs, tokenId)
	}
	if len(tokenIDs) != 2 {
		err := fmt.Errorf("unable to extract token ID: slug = %s, yes = %t, CLOBTokenIDs = %s", market.Slug, yes, market.CLOBTokenIDs)
		log.Printf("Warning: %v", err)
		return "", err
	}
	if yes {
		return tokenIDs[0], nil
	} else {
		return tokenIDs[1], nil
	}
}

func SubscribeToMarkets(assetIDs []string, callback func (BookMessage) bool) error {
	if len(assetIDs) > MarketChannelLimit {
		log.Fatalf("Too many assets to subscribe to (%d)", len(assetIDs))
	}
	url := "wss://ws-subscriptions-clob.polymarket.com/ws/market"
	connection, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("Failed to connect to market channel: %v", err)
	}
	defer connection.Close()
	subscription := Subscription{
		AssetIDs: &assetIDs,
		Type: "market",
	}
	subscriptionData, err := json.Marshal(subscription)
	if err != nil {
		return fmt.Errorf("Failed to serialize subscription object: %v\n", err)
	}
	err = connection.WriteMessage(websocket.TextMessage, subscriptionData)
	if err != nil {
		return fmt.Errorf("Failed to send subscription data: %v\n", err)
	}
	go func () {
		for {
			pingData := []byte("PING")
			err := connection.WriteMessage(websocket.TextMessage, pingData)
			if err != nil {
				log.Printf("Failed to send ping: %v", err)
				connection.Close()
				break
			}
			time.Sleep(10 * time.Second)
		}
	}()
	run := true
	for run {
		_, message, err := connection.ReadMessage()
		if err != nil {
			return fmt.Errorf("Failed to read message: %v\n", err)
		}
		messageString := string(message)
		if messageString == "PONG" {
			continue
		}
		if len(messageString) > 0 && messageString[0] == '{' {
			var bookMessage BookMessage
			err = json.Unmarshal(message, &bookMessage)
			if err != nil {
				return fmt.Errorf("Failed to deserialize book message: %v\n", err)
			}
			run = callback(bookMessage)
		} else {
			var bookMessages []BookMessage
			err = json.Unmarshal(message, &bookMessages)
			if err != nil {
				return fmt.Errorf("Failed to deserialize multiple book messages: %v\n", err)
			}
			for _, bookMessage := range bookMessages {
				run = callback(bookMessage)
				if !run {
					break
				}
			}
		}
	}
	return nil
}