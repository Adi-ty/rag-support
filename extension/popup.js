// DOM Elements
const apiUrlInput = document.getElementById('api-url');
const geminiKeyInput = document.getElementById('gemini-key');
const saveSettingsBtn = document.getElementById('save-settings');
const settingsStatus = document.getElementById('settings-status');
const extractBtn = document.getElementById('extract-btn');
const generateBtn = document.getElementById('generate-btn');
const ticketInfo = document.getElementById('ticket-info');
const ticketSubject = document.getElementById('ticket-subject');
const customerMessage = document.getElementById('customer-message');
const loading = document.getElementById('loading');
const responseSection = document.getElementById('response-section');
const responseText = document.getElementById('response-text');
const sourcesSection = document.getElementById('sources-section');
const sourcesList = document.getElementById('sources-list');
const ragStatus = document.getElementById('rag-status');
const confidence = document.getElementById('confidence');
const copyBtn = document.getElementById('copy-btn');
const copyStatus = document.getElementById('copy-status');
const errorMessage = document.getElementById('error-message');

// State
let extractedData = null;

// Initialize
document.addEventListener('DOMContentLoaded', loadSettings);

// Event Listeners
saveSettingsBtn.addEventListener('click', saveSettings);
extractBtn.addEventListener('click', extractTicket);
generateBtn.addEventListener('click', generateReply);
copyBtn.addEventListener('click', copyReply);

// Load saved settings
async function loadSettings() {
  try {
    const result = await chrome.storage.sync.get(['apiUrl', 'geminiKey']);
    if (result.apiUrl) apiUrlInput.value = result.apiUrl;
    if (result.geminiKey) geminiKeyInput.value = result.geminiKey;
  } catch (error) {
    console.error('Failed to load settings:', error);
  }
}

// Save settings
async function saveSettings() {
  const apiUrl = apiUrlInput.value.trim();
  const geminiKey = geminiKeyInput.value.trim();

  if (!apiUrl || !geminiKey) {
    showStatus(settingsStatus, 'Please fill in both fields', 'error');
    return;
  }

  try {
    await chrome.storage.sync.set({ apiUrl, geminiKey });
    showStatus(settingsStatus, '✓ Settings saved!', 'success');
  } catch (error) {
    showStatus(settingsStatus, 'Failed to save settings', 'error');
  }
}

// Extract ticket data from Zendesk
async function extractTicket() {
  hideError();
  extractBtn.disabled = true;
  extractBtn.textContent = '⏳ Extracting...';

  try {
    const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
    
    if (!tab.url || !tab.url.includes('zendesk.com')) {
      throw new Error('Please open a Zendesk ticket first');
    }

    // Inject and execute content script
    const results = await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      func: extractZendeskData
    });

    const data = results[0]?.result;
    
    if (!data || !data.customerMessage) {
      throw new Error('Could not extract ticket data. Make sure you\'re on a ticket page.');
    }

    extractedData = data;
    
    // Update UI
    ticketSubject.textContent = data.subject || '(No subject)';
    customerMessage.textContent = truncateText(data.customerMessage, 100);
    ticketInfo.classList.remove('hidden');
    generateBtn.disabled = false;

  } catch (error) {
    showError(error.message);
    extractedData = null;
  } finally {
    extractBtn.disabled = false;
    extractBtn.textContent = '📝 Extract Ticket';
  }
}

// Function to be injected into Zendesk page
function extractZendeskData() {
  const data = {
    subject: '',
    customerMessage: '',
    previousMessages: [],
    ticketUrl: window.location.href
  };

  // IMPORTANT: Zendesk uses internal tabs. We need to find the ACTIVE/VISIBLE ticket pane
  // Look for the currently visible workspace or ticket panel
  
  // Find the active ticket pane (visible one, not hidden tabs)
  const activePane = document.querySelector('[data-test-id="ticket-workspace"]:not([hidden])') ||
                     document.querySelector('.workspace:not(.hidden)') ||
                     document.querySelector('[role="tabpanel"][aria-hidden="false"]') ||
                     document.querySelector('.ticket-pane.is-active') ||
                     document.querySelector('[data-test-id="conversation-pane"]');

  // Use activePane as the search root, fallback to document
  const searchRoot = activePane || document;

  // Get ticket subject - search within active pane first
  const subjectSelectors = [
    '[data-test-id="ticket-pane-subject"]',
    '[data-test-id="header-tab-title"]',
    '.ticket-subject',
    '.ticket_subject',
    'h1.subject',
    '.omni-conversation-title'
  ];
  
  for (const selector of subjectSelectors) {
    const el = searchRoot.querySelector(selector) || document.querySelector(selector);
    if (el && el.textContent.trim()) {
      data.subject = el.textContent.trim();
      break;
    }
  }

  // Get conversation messages from ACTIVE pane only
  const messageSelectors = [
    '[data-test-id="omnichannel-message-content"]',
    '[data-test-id="conversation-message"]',
    '.comment-body',
    '.zd-comment',
    '.message-body',
    '.event .comment'
  ];

  let messages = [];
  for (const selector of messageSelectors) {
    const els = searchRoot.querySelectorAll(selector);
    if (els.length > 0) {
      messages = Array.from(els);
      break;
    }
  }

  if (messages.length > 0) {
    // Get the LAST customer message (most recent), not first
    // Customer messages are usually public comments
    const customerMessages = messages.filter(el => {
      const parent = el.closest('[data-test-id="public-comment"]') || 
                     el.closest('.is-public') ||
                     el.closest('.comment');
      return parent !== null;
    });

    if (customerMessages.length > 0) {
      // Take the most recent customer message
      data.customerMessage = customerMessages[customerMessages.length - 1].textContent.trim();
    } else {
      // Fallback to first message
      data.customerMessage = messages[0].textContent.trim();
    }
    
    // Get previous messages for context (limit to 3)
    if (messages.length > 1) {
      data.previousMessages = messages.slice(-4, -1).map((el, index) => ({
        author: el.closest('.is-agent') ? 'agent' : 'customer',
        body: el.textContent.trim().substring(0, 300)
      }));
    }
  }

  // Fallback: try rich text container within active pane
  if (!data.customerMessage) {
    const richText = searchRoot.querySelector('[data-test-id="rich-text-container"]');
    if (richText) {
      data.customerMessage = richText.textContent.trim();
    }
  }

  // Fallback 2: Search entire document if searchRoot failed
  if (!data.customerMessage) {
    const fallbackSelectors = [
      '[data-test-id="omnichannel-message-content"]',
      '.comment-body',
      '.zd-comment', 
      '.message-body',
      '[data-garden-id="typography.paragraph"]',
      'article p',
      '.ticket-description',
      '.ember-view .comment'
    ];
    
    for (const selector of fallbackSelectors) {
      const els = document.querySelectorAll(selector);
      if (els.length > 0) {
        data.customerMessage = els[0].textContent.trim();
        break;
      }
    }
  }

  // Last resort: grab any substantial text from main content
  if (!data.customerMessage) {
    const mainContent = document.querySelector('main, [role="main"], .main-panes, #main_panes');
    if (mainContent) {
      const paragraphs = mainContent.querySelectorAll('p');
      for (const p of paragraphs) {
        const text = p.textContent.trim();
        if (text.length > 30) {
          data.customerMessage = text.substring(0, 1000);
          break;
        }
      }
    }
  }

  // Debug: Log what we found
  console.log('[RAG Assistant] Extracted:', {
    subject: data.subject,
    messageLength: data.customerMessage.length,
    url: data.ticketUrl,
    searchRootFound: !!activePane
  });

  return data;
}

// Generate reply using backend API
async function generateReply() {
  if (!extractedData) {
    showError('Please extract ticket data first');
    return;
  }

  const settings = await chrome.storage.sync.get(['apiUrl', 'geminiKey']);
  
  if (!settings.apiUrl || !settings.geminiKey) {
    showError('Please configure API URL and Gemini Key in settings');
    return;
  }

  hideError();
  responseSection.classList.add('hidden');
  loading.classList.remove('hidden');
  generateBtn.disabled = true;

  try {
    const response = await fetch(`${settings.apiUrl}/quick-response`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json'
      },
      body: JSON.stringify({
        customer_message: extractedData.customerMessage,
        ticket_subject: extractedData.subject,
        previous_messages: extractedData.previousMessages,
        is_initial_contact: extractedData.previousMessages.length === 0,
        gemini_key: settings.geminiKey
      })
    });

    if (!response.ok) {
      const errorText = await response.text();
      throw new Error(errorText || `API error: ${response.status}`);
    }

    const result = await response.json();
    displayResponse(result);

  } catch (error) {
    showError(`Failed to generate reply: ${error.message}`);
  } finally {
    loading.classList.add('hidden');
    generateBtn.disabled = false;
  }
}

// Display the generated response
function displayResponse(result) {
  responseText.textContent = result.answer;
  
  // Show RAG status
  if (result.used_rag) {
    ragStatus.textContent = '✓ Used Documentation';
    ragStatus.className = 'badge rag-yes';
  } else {
    ragStatus.textContent = '⚠ General Response';
    ragStatus.className = 'badge rag-no';
  }

  // Show confidence if available
  if (result.confidence) {
    const conf = Math.round(result.confidence * 100);
    confidence.textContent = `${conf}% Confidence`;
    confidence.classList.remove('hidden');
  } else {
    confidence.classList.add('hidden');
  }

  // Show sources if available
  if (result.sources && result.sources.length > 0) {
    sourcesList.innerHTML = '';
    const uniqueSources = [...new Set(result.sources)];
    uniqueSources.forEach(source => {
      const li = document.createElement('li');
      const a = document.createElement('a');
      a.href = source;
      a.target = '_blank';
      a.textContent = source;
      li.appendChild(a);
      sourcesList.appendChild(li);
    });
    sourcesSection.classList.remove('hidden');
  } else {
    sourcesSection.classList.add('hidden');
  }

  responseSection.classList.remove('hidden');
}

// Copy reply to clipboard
async function copyReply() {
  const text = responseText.textContent;
  
  try {
    await navigator.clipboard.writeText(text);
    showStatus(copyStatus, '✓ Copied to clipboard!', 'success');
  } catch (error) {
    showStatus(copyStatus, 'Failed to copy', 'error');
  }
}

// Utility functions
function showStatus(element, message, type) {
  element.textContent = message;
  element.className = `status ${type}`;
  element.classList.remove('hidden');
  setTimeout(() => element.classList.add('hidden'), 3000);
}

function showError(message) {
  errorMessage.textContent = message;
  errorMessage.classList.remove('hidden');
}

function hideError() {
  errorMessage.classList.add('hidden');
}

function truncateText(text, maxLength) {
  if (text.length <= maxLength) return text;
  return text.substring(0, maxLength) + '...';
}
