// Content script for Zendesk pages
// This script runs automatically on Zendesk pages to enable communication with the popup

// Listen for messages from the popup
chrome.runtime.onMessage.addListener((request, sender, sendResponse) => {
  if (request.action === 'extractTicket') {
    const data = extractTicketData();
    sendResponse(data);
  }
  return true; // Keep the message channel open for async response
});

// Extract ticket data from the current page
function extractTicketData() {
  const data = {
    subject: '',
    customerMessage: '',
    previousMessages: [],
    url: window.location.href
  };

  // Extract ticket subject - try multiple selectors
  const subjectSelectors = [
    '[data-test-id="ticket-pane-subject"]',
    '[data-test-id="header-tab-title"]',
    '.ticket-subject',
    '.ticket_subject',
    'h1.subject',
    '[data-garden-id="typography.ellipsis"]',
    '.omni-conversation-title',
    '.ticket-title'
  ];

  for (const selector of subjectSelectors) {
    const el = document.querySelector(selector);
    if (el && el.textContent.trim()) {
      data.subject = el.textContent.trim();
      break;
    }
  }

  // Extract conversation messages
  const messageContainers = [
    '[data-test-id="omnichannel-message-content"]',
    '[data-test-id="conversation-message"]',
    '.comment-body',
    '.zd-comment',
    '.message-body',
    '.event-container .event-body',
    '[role="article"]'
  ];

  let messageElements = [];
  for (const selector of messageContainers) {
    const els = document.querySelectorAll(selector);
    if (els.length > 0) {
      messageElements = Array.from(els);
      break;
    }
  }

  if (messageElements.length > 0) {
    // First message is typically from the customer
    data.customerMessage = messageElements[0].textContent.trim();

    // Collect previous messages for context (limit to 5)
    for (let i = 1; i < Math.min(messageElements.length, 6); i++) {
      const el = messageElements[i];
      const isAgent = el.closest('[data-test-id="agent-message"]') !== null ||
                      el.classList.contains('agent-comment') ||
                      el.closest('.is-agent') !== null;
      
      data.previousMessages.push({
        author: isAgent ? 'agent' : 'customer',
        body: el.textContent.trim().substring(0, 500)
      });
    }
  }

  // Fallback extraction methods
  if (!data.customerMessage) {
    // Try rich text container
    const richText = document.querySelector('[data-test-id="rich-text-container"]');
    if (richText) {
      data.customerMessage = richText.textContent.trim();
    }
  }

  if (!data.customerMessage) {
    // Try to find any conversation content
    const conversationPane = document.querySelector('[data-test-id="conversation-pane"]') ||
                             document.querySelector('.conversation-pane') ||
                             document.querySelector('#conversation-pane');
    if (conversationPane) {
      const firstParagraph = conversationPane.querySelector('p');
      if (firstParagraph) {
        data.customerMessage = firstParagraph.textContent.trim();
      }
    }
  }

  return data;
}

// Notify that content script is ready
console.log('[RAG Assistant] Content script loaded on Zendesk page');
